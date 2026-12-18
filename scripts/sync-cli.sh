#!/bin/sh
set -eu

ROOT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)"

rm -rf "$ROOT_DIR/cli/skills/toolbay/references" "$ROOT_DIR/internal/skills/references"
mkdir -p "$ROOT_DIR/cli/skills/toolbay/references" "$ROOT_DIR/internal/skills/references" "$ROOT_DIR/internal/api"

cp "$ROOT_DIR/skills/toolbay/SKILL.md" "$ROOT_DIR/cli/skills/toolbay/SKILL.md"
cp "$ROOT_DIR/skills/toolbay/SKILL.md" "$ROOT_DIR/internal/skills/SKILL.md"
cp "$ROOT_DIR/skills/toolbay/references/"*.md "$ROOT_DIR/cli/skills/toolbay/references/"
cp "$ROOT_DIR/skills/toolbay/references/"*.md "$ROOT_DIR/internal/skills/references/"

cp "$ROOT_DIR/web/public/apple-touch-icon.png" "$ROOT_DIR/internal/api/apple-touch-icon.png"
cp "$ROOT_DIR/web/public/brand-logo.png" "$ROOT_DIR/internal/api/brand-logo.png"
cp "$ROOT_DIR/web/public/favicon-64x64.png" "$ROOT_DIR/internal/api/favicon.png"
cp "$ROOT_DIR/web/public/pwa-192x192.png" "$ROOT_DIR/internal/api/pwa-192.png"
cp "$ROOT_DIR/web/public/pwa-512x512.png" "$ROOT_DIR/internal/api/pwa-512.png"
cp "$ROOT_DIR/web/public/pwa-maskable-512x512.png" "$ROOT_DIR/internal/api/pwa-maskable-512.png"

TMP_PACK_DIR="$(mktemp -d)"
trap 'rm -rf "$TMP_PACK_DIR"' EXIT INT TERM

TARBALL_NAME="$(cd "$ROOT_DIR/cli" && npm pack --silent --pack-destination "$TMP_PACK_DIR")"
cp "$TMP_PACK_DIR/$TARBALL_NAME" "$ROOT_DIR/internal/skills/toolbay-cli.tgz"

echo "Synced SKILL.md, references/*.md, brand icons, and $TARBALL_NAME -> internal/skills/toolbay-cli.tgz"
