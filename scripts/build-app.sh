#!/bin/bash
# Builds dist/macflock.app: the menu bar app with the macflock binary inside.
# Usage: scripts/build-app.sh   (or: make app; make release packages it)
set -euo pipefail
cd "$(dirname "$0")/.."

VERSION="${VERSION:-0.3.0}"
APP="dist/macflock.app"

echo "· building macflock"
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w -X main.version=$VERSION" -o bin/macflock ./cmd/macflock

echo "· building the Mac app"
(cd FlockBar && swift build -c release)

echo "· assembling $APP"
rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"
cp FlockBar/.build/release/FlockBar "$APP/Contents/MacOS/macflock"
cp bin/macflock "$APP/Contents/Resources/macflock"
cp -R FlockBar/Fonts "$APP/Contents/Resources/Fonts"
iconutil -c icns FlockBar/Icon/AppIcon.iconset -o "$APP/Contents/Resources/AppIcon.icns"

cat > "$APP/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>macflock</string>
  <key>CFBundleDisplayName</key><string>macflock</string>
  <key>CFBundleIdentifier</key><string>dev.macflock.flockbar</string>
  <key>CFBundleExecutable</key><string>macflock</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$VERSION</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>NSHighResolutionCapable</key><true/>
  <key>LSUIElement</key><true/>
  <key>NSLocalNetworkUsageDescription</key><string>macflock connects your Macs on this network into one pool and sends work between them.</string>
  <key>NSBonjourServices</key><array><string>_macflock._tcp</string></array>
  <key>NSAppTransportSecurity</key>
  <dict><key>NSAllowsArbitraryLoads</key><true/></dict>
</dict>
</plist>
EOF

# Ad-hoc signature so Apple Silicon will launch the bundle. install.sh fetches
# it with curl, which doesn't mark it as downloaded, so Gatekeeper doesn't ask.
# (A copy downloaded in a browser needs right-click > Open the first time.)
codesign --force --deep --sign - "$APP"

echo "✓ $APP"
echo "  open it:  open $APP"
