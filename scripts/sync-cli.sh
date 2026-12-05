#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

mkdir -p "$ROOT_DIR/cli/skills/toolbay" "$ROOT_DIR/internal/skills"

cp "$ROOT_DIR/skills/toolbay/SKILL.md" "$ROOT_DIR/cli/skills/toolbay/SKILL.md"
cp "$ROOT_DIR/skills/toolbay/SKILL.md" "$ROOT_DIR/internal/skills/SKILL.md"

TMP_PACK_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_PACK_DIR"' EXIT

TARBALL_NAME="$(cd "$ROOT_DIR/cli" && npm pack --silent --pack-destination "$TMP_PACK_DIR")"
cp "$TMP_PACK_DIR/$TARBALL_NAME" "$ROOT_DIR/internal/skills/toolbay-cli.tgz"

echo "Synced SKILL.md and $TARBALL_NAME -> internal/skills/toolbay-cli.tgz"
