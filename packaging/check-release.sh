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

check_versions() {
    local version=$1 build=$2
    grep -Fxq "Dense Notes $version" NOTICE
    grep -Fq "versionName \"$version\"" "$gradle"
    grep -Eq "versionCode ${build}[[:space:]]*$" "$gradle"
    grep -Fq "CFBundleVersion</key><string>$build</string>" packaging/Info.plist
    grep -Fq "CFBundleShortVersionString</key><string>${version%%-*}</string>" packaging/Info.plist
}

# Local builds must agree before the release workflow overwrites the versions.
version=$(sed -n '1s/^Dense Notes //p' NOTICE)
build=$(awk '$1 == "versionCode" {print $2}' "$gradle")
check_versions "$version" "$build"

# The first tagged release must upgrade build 3 and the next run must advance.
test "$(stamp v1.0.0 1)" = 1.0.0
check_versions 1.0.0 4
test "$(stamp 1.1.0 2)" = 1.1.0
check_versions 1.1.0 5
for tag in v12.3.4 12.3.4 v12.3.4-rc.5; do
    version=${tag#v}
    test "$(stamp "$tag" 95)" = "$version"
    check_versions "$version" 98
done
for tag in v1.2 v01.2.3 1.2.3-rc.01 v1.2.3- 'v1.2.3&bad' v1.2.3/path; do
    if stamp "$tag" 96 2>/dev/null; then
        echo "Accepted an invalid version tag $tag" >&2
        exit 1
    fi
done
if stamp v1.2.3 2099999998 2>/dev/null; then
    echo "Accepted a build number above Android's limit" >&2
    exit 1
fi
