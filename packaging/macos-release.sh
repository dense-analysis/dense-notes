#!/bin/sh
set -eu
umask 022

archive=${1:?Pass a destination ZIP path}
dir=$(dirname "$archive")
mkdir -p "$dir"
work=$(mktemp -d "$dir/.macos.XXXXXXXX")
trap 'rm -rf "$work"' EXIT

payload=$work/payload
app="$payload/Dense Notes.app"
contents=$app/Contents
binary=$contents/MacOS/dense-notes
mkdir -p "$contents/MacOS" "$contents/Resources" "$payload/licenses"
cp packaging/Info.plist "$contents/"
cp packaging/AppIcon.icns "$contents/Resources/"
cp LICENSE NOTICE "$payload/"
cp licenses/THIRD-PARTY.txt "$payload/licenses/"

# Go passes the Darwin architecture flag to Apple Clang for each slice.
SDKROOT=$(xcrun --sdk macosx --show-sdk-path)
MACOSX_DEPLOYMENT_TARGET=$(plutil -extract LSMinimumSystemVersion raw -o - packaging/Info.plist)
export SDKROOT MACOSX_DEPLOYMENT_TARGET
export GOOS=darwin CGO_ENABLED=1 CC=clang CXX=clang++
for arch in amd64 arm64; do
    GOARCH=$arch go build -trimpath -ldflags="-s -w" -o "$work/$arch" ./cmd/dense-notes
done
lipo -create "$work/amd64" "$work/arm64" -output "$binary"
chmod 755 "$binary"
codesign --force --sign - --timestamp=none "$app"

# Verify the extracted archive before replacing any previous release.
ditto -c -k --sequesterRsrc "$payload" "$work/release.zip"
ditto -x -k "$work/release.zip" "$work/check"
app="$work/check/Dense Notes.app"
info=$app/Contents/Info.plist
binary=$app/Contents/MacOS/dense-notes
plutil -lint "$info"
cmp packaging/Info.plist "$info"
test "$(plutil -extract CFBundleIdentifier raw -o - "$info")" = app.densenotes
test "$(plutil -extract CFBundleExecutable raw -o - "$info")" = dense-notes
test "$(plutil -extract CFBundlePackageType raw -o - "$info")" = APPL
test "$(plutil -extract CFBundleIconFile raw -o - "$info")" = AppIcon.icns
test -x "$binary"
lipo "$binary" -verify_arch x86_64 arm64
codesign --verify --strict --all-architectures --verbose=2 "$app"
cmp packaging/AppIcon.icns "$app/Contents/Resources/AppIcon.icns"
for file in LICENSE NOTICE licenses/THIRD-PARTY.txt; do
    cmp "$file" "$work/check/$file"
done
mv "$work/release.zip" "$archive"
