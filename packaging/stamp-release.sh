#!/usr/bin/env bash
# Run in a disposable checkout. Keep the tagged source and local builds intact.
set -euo pipefail
export LC_ALL=C

version=${1#v}
run=$2
number='(0|[1-9][0-9]*)'
identifier='(0|[1-9][0-9]*|[0-9]*[A-Za-z-][A-Za-z0-9-]*)'
pattern="^$number\\.$number\\.$number(-$identifier(\\.$identifier)*)?$"
if [[ ! $version =~ $pattern ]]; then
    echo 'Expected a version tag such as v1.2.3 or 1.2.3-rc.1' >&2
    exit 1
fi
if [[ ! $run =~ ^[1-9][0-9]{0,9}$ ]] || (( run > 2099999997 )); then
    echo 'Invalid workflow run number' >&2
    exit 1
fi

# Build 3 preceded the first release. A rerun of the same release keeps its ID.
build=$((run + 3))
# The short version in a Mac bundle must contain only three numeric parts.
short=${version%%-*}
gradle=packages/mobile/android/app/build.gradle
plist=packaging/Info.plist

# Both BSD and GNU sed accept a backup suffix. Keep backups out of the assets.
sed -i.bak "1s/^Dense Notes .*/Dense Notes $version/" NOTICE
sed -i.bak -E \
    -e "s/versionCode [0-9]+/versionCode $build/" \
    -e "s/versionName \"[^\"]+\"/versionName \"$version\"/" "$gradle"
sed -i.bak -E \
    -e "s|(CFBundleVersion</key><string>)[^<]+|\\1$build|" \
    -e "s|(CFBundleShortVersionString</key><string>)[^<]+|\\1$short|" "$plist"

# Fail the build if a source format change left stale version metadata.
grep -Fxq "Dense Notes $version" NOTICE
grep -Fq "versionName \"$version\"" "$gradle"
grep -Eq "versionCode ${build}[[:space:]]*$" "$gradle"
grep -Fq "<key>CFBundleVersion</key><string>$build</string>" "$plist"
grep -Fq "<key>CFBundleShortVersionString</key><string>$short</string>" "$plist"
printf '%s\n' "$version"
