#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
IOS_DIR="$ROOT_DIR/ios"

if [[ ! -f "$IOS_DIR/Local.xcconfig" ]]; then
  echo "ERROR: $IOS_DIR/Local.xcconfig not found. Copy ios/README.md instructions to create it first." >&2
  exit 1
fi

DEV_DIR="${DEVELOPER_DIR:-/Applications/Xcode.app/Contents/Developer}"
if [[ ! -d "$DEV_DIR" ]]; then
  echo "ERROR: Xcode not found at $DEV_DIR. Set DEVELOPER_DIR to your Xcode.app/Contents/Developer." >&2
  exit 1
fi

# Auto-increment CFBundleVersion in project.yml and Info.plist
CURRENT_BUILD="$(grep -E 'CFBundleVersion:\s*"[0-9]+"' "$IOS_DIR/project.yml" | sed -E 's/.*"([0-9]+)".*/\1/' | head -n 1)"
NEXT_BUILD="$((CURRENT_BUILD + 1))"
echo "Bumping iOS CFBundleVersion: ${CURRENT_BUILD} -> ${NEXT_BUILD}"

sed -i '' -E "s/(CFBundleVersion:[[:space:]]*\")${CURRENT_BUILD}(\")/\1${NEXT_BUILD}\2/" "$IOS_DIR/project.yml"
perl -0777 -i -pe "s|(<key>CFBundleVersion</key>\s*<string>)${CURRENT_BUILD}(</string>)|\${1}${NEXT_BUILD}\${2}|" "$IOS_DIR/FeitinApp/Info.plist"

ARCHIVE_PATH="$(mktemp -d /tmp/feitin-archive-XXXXXX)/Feitin.xcarchive"
EXPORT_PATH="$(mktemp -d /tmp/feitin-export-XXXXXX)"
EXPORT_PLIST="$(mktemp /tmp/feitin-export-options-XXXXXX.plist)"
trap 'rm -rf "$(dirname "$ARCHIVE_PATH")" "$EXPORT_PATH" "$EXPORT_PLIST"' EXIT

cat > "$EXPORT_PLIST" <<'EOF'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>method</key>
  <string>app-store-connect</string>
  <key>destination</key>
  <string>upload</string>
  <key>signingStyle</key>
  <string>automatic</string>
  <key>uploadSymbols</key>
  <true/>
</dict>
</plist>
EOF

cd "$IOS_DIR"
echo "Archiving FeitinApp build ${NEXT_BUILD}..."
DEVELOPER_DIR="$DEV_DIR" xcodebuild \
  -project Feitin.xcodeproj \
  -scheme FeitinApp \
  -configuration Release \
  -destination 'generic/platform=iOS' \
  -xcconfig Local.xcconfig \
  -archivePath "$ARCHIVE_PATH" \
  -allowProvisioningUpdates \
  archive

echo "Uploading FeitinApp build ${NEXT_BUILD} to TestFlight..."
DEVELOPER_DIR="$DEV_DIR" xcodebuild \
  -exportArchive \
  -archivePath "$ARCHIVE_PATH" \
  -exportOptionsPlist "$EXPORT_PLIST" \
  -exportPath "$EXPORT_PATH" \
  -allowProvisioningUpdates

echo "Done! Build ${NEXT_BUILD} uploaded to TestFlight."
