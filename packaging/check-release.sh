#!/usr/bin/env bash
# Exercise the tag parser and both package formats without editing the checkout.
set -euo pipefail
root=$PWD
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
gradle=packages/mobile/android/app/build.gradle
mkdir -p "$work/packaging" "$work/${gradle%/*}"
cp NOTICE "$work/"
cp packaging/Info.plist "$work/packaging/"
cp "$gradle" "$work/$gradle"
cd "$work"

stamp() {
    bash "$root/packaging/stamp-release.sh" "$@"
}

for tag in v12.3.4 12.3.4 v12.3.4-rc.5; do
    version=${tag#v}
    test "$(stamp "$tag" 95)" = "$version"
    grep -Fxq "Dense Notes $version" NOTICE
    grep -Fq "versionName \"$version\"" "$gradle"
    grep -Eq 'versionCode 97[[:space:]]*$' "$gradle"
    grep -Fq 'CFBundleVersion</key><string>97</string>' packaging/Info.plist
    grep -Fq 'CFBundleShortVersionString</key><string>12.3.4</string>' packaging/Info.plist
done
for tag in v1.2 v01.2.3 1.2.3-rc.01 v1.2.3- 'v1.2.3&bad' v1.2.3/path; do
    if stamp "$tag" 96 2>/dev/null; then
        echo "Accepted an invalid version tag $tag" >&2
        exit 1
    fi
done
if stamp v1.2.3 2099999999 2>/dev/null; then
    echo "Accepted a build number above Android's limit" >&2
    exit 1
fi
