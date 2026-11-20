#!/usr/bin/env bash
# Build a self-contained epubr.app bundle for macOS.
#
# Output:
#   target/release/bundle/epubr.app
#
# The bundle declares .epub files as a viewable document type via
# CFBundleDocumentTypes (see macos/Info.plist), so Finder will offer
# "Open With → epubr" once the bundle is moved to /Applications and the
# Launch Services database has indexed it.
set -euo pipefail

ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)"
APP_NAME="epubr"
BUNDLE_DIR="$ROOT/target/release/bundle/${APP_NAME}.app"
PLIST_SRC="$ROOT/macos/Info.plist"

cd "$ROOT"
echo "Building arm64 binary…"
cargo build --release --target aarch64-apple-darwin
BIN="target/aarch64-apple-darwin/release/${APP_NAME}"

echo "Assembling ${BUNDLE_DIR}…"
rm -rf "$BUNDLE_DIR"
mkdir -p "$BUNDLE_DIR/Contents/MacOS"
mkdir -p "$BUNDLE_DIR/Contents/Resources"

cp "$PLIST_SRC" "$BUNDLE_DIR/Contents/Info.plist"
cp "$BIN" "$BUNDLE_DIR/Contents/MacOS/${APP_NAME}"
chmod +x "$BUNDLE_DIR/Contents/MacOS/${APP_NAME}"

# Ad-hoc sign so Gatekeeper lets the local user run it without modal hassle.
codesign --force --deep --sign - "$BUNDLE_DIR" >/dev/null 2>&1 || true

echo "Done: $BUNDLE_DIR"
echo "Run with:  open \"$BUNDLE_DIR\""
echo "Or drag it into /Applications to register the .epub file association."
