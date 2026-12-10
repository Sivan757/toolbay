#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
CHANGELOG="$ROOT_DIR/CHANGELOG.md"

usage() {
  cat <<'EOF'
Usage:
  scripts/extract-release-notes.sh --check
  scripts/extract-release-notes.sh <tag-or-version> [output-file]
EOF
}

if [ $# -lt 1 ]; then
  usage >&2
  exit 1
fi

if [ ! -f "$CHANGELOG" ]; then
  echo "Error: CHANGELOG.md not found at $CHANGELOG" >&2
  exit 1
fi

if [ "$1" = "--check" ]; then
  awk '
    function check_prev(    clean_en, clean_zh) {
      if (ver == "") return
      if (!seen_en) {
        printf "CHANGELOG check failed: [%s] is missing \"### English\" section\n", ver > "/dev/stderr"
        failed = 1
      } else {
        clean_en = body_en
        gsub(/[ \t\r\n#-]/, "", clean_en)
        if (clean_en == "") {
          printf "CHANGELOG check failed: [%s] has an empty \"### English\" section\n", ver > "/dev/stderr"
          failed = 1
        }
      }
      if (!seen_zh) {
        printf "CHANGELOG check failed: [%s] is missing \"### 中文\" section\n", ver > "/dev/stderr"
        failed = 1
      } else {
        clean_zh = body_zh
        gsub(/[ \t\r\n#-]/, "", clean_zh)
        if (clean_zh == "") {
          printf "CHANGELOG check failed: [%s] has an empty \"### 中文\" section\n", ver > "/dev/stderr"
          failed = 1
        }
      }
    }
    /^## \[/ {
      check_prev()
      line = $0
      sub(/^## \[/, "", line)
      sub(/\].*$/, "", line)
      ver = line
      seen_en = 0
      seen_zh = 0
      lang = ""
      body_en = ""
      body_zh = ""
      count++
      next
    }
    ver != "" && /^### English[ \t]*$/ {
      seen_en = 1
      lang = "en"
      next
    }
    ver != "" && /^### 中文[ \t]*$/ {
      seen_zh = 1
      lang = "zh"
      next
    }
    ver != "" && /^---[ \t]*$/ {
      next
    }
    ver != "" && lang == "en" {
      body_en = body_en "\n" $0
      next
    }
    ver != "" && lang == "zh" {
      body_zh = body_zh "\n" $0
      next
    }
    END {
      check_prev()
      if (count == 0) {
        print "CHANGELOG check failed: no version headings found" > "/dev/stderr"
        exit 1
      }
      if (failed) exit 1
      printf "CHANGELOG bilingual check passed (%d releases verified).\n", count
    }
  ' "$CHANGELOG"
  exit 0
fi

RAW_TAG="$1"
VERSION="${RAW_TAG#v}"
TAG="v${VERSION}"
OUTPUT_FILE="${2:-}"

BODY="$(
  awk -v target="$VERSION" '
    BEGIN { in_target = 0 }
    /^## \[/ {
      line = $0
      sub(/^## \[/, "", line)
      sub(/\].*$/, "", line)
      if (line == target) {
        in_target = 1
        next
      }
      if (in_target) {
        exit
      }
    }
    in_target {
      print
    }
  ' "$CHANGELOG"
)"

if [ -z "${BODY//[[:space:]]/}" ]; then
  echo "Error: Version [$VERSION] not found or empty in CHANGELOG.md" >&2
  exit 1
fi

if ! printf '%s\n' "$BODY" | grep -q '^### English[[:space:]]*$'; then
  echo "Error: Version [$VERSION] in CHANGELOG.md is missing '### English'" >&2
  exit 1
fi

if ! printf '%s\n' "$BODY" | grep -q '^### 中文[[:space:]]*$'; then
  echo "Error: Version [$VERSION] in CHANGELOG.md is missing '### 中文'" >&2
  exit 1
fi

# Strip trailing horizontal rules / blank lines from extracted changelog section
CLEAN_BODY="$(
  printf '%s\n' "$BODY" | awk '
    { lines[NR] = $0 }
    END {
      last = NR
      while (last > 0 && (lines[last] ~ /^[ \t]*$/ || lines[last] ~ /^---[ \t]*$/)) {
        last--
      }
      first = 1
      while (first <= last && lines[first] ~ /^[ \t]*$/) {
        first++
      }
      for (i = first; i <= last; i++) {
        print lines[i]
      }
    }
  '
)"

RENDERED="$(cat <<EOF
## ToolBay ${TAG} Release Notes / ${TAG} 版本发行说明

${CLEAN_BODY}

---

### Quick Start / 快速使用

- **Docker Image / 容器镜像**: \`docker pull ghcr.io/sivan757/toolbay:${TAG}\`
- **Prebuilt Binaries / 预编译二进制包**: Download the archive for your OS/arch from Assets below and verify with \`SHA256SUMS.txt\`. / 在下方 Assets 下载对应系统与架构的压缩包，并可使用 \`SHA256SUMS.txt\` 校验完整性。
- **CLI Package / 命令行安装包**: \`toolbay-cli-${TAG}.tgz\` (\`npm install -g https://github.com/Sivan757/toolbay/releases/download/${TAG}/toolbay-cli-${TAG}.tgz\`)
- **Full Changelog / 完整历史日志**: [CHANGELOG.md](https://github.com/Sivan757/toolbay/blob/main/CHANGELOG.md)
EOF
)"

if [ -n "$OUTPUT_FILE" ]; then
  mkdir -p "$(dirname "$OUTPUT_FILE")"
  printf '%s\n' "$RENDERED" > "$OUTPUT_FILE"
else
  printf '%s\n' "$RENDERED"
fi
