#!/bin/sh
set -eu

release=20251108
arch=$(uname -m)
case "$arch" in
    x86_64) digest=2fca8b443c92510f1483a883f60061ad09b46b978b2631c807cd873a47ec260d ;;
    aarch64) digest=00cbdfcf917cc6c0ff6d3347d59e0ca1f7f45a6df1a428a0d6d8a78664d87444 ;;
    *) echo "No pinned AppImage runtime for $arch" >&2; exit 1 ;;
esac

mkdir -p out/tools
work=$(mktemp -d out/.appimage.XXXXXXXX)
trap 'rm -rf "$work"' EXIT
runtime=out/tools/runtime-$release-$arch
if [ ! -f "$runtime" ]; then
    curl -fsSL --retry 2 -o "$work/runtime" \
        "https://github.com/AppImage/type2-runtime/releases/download/$release/runtime-$arch"
    printf '%s  %s\n' "$digest" "$work/runtime" | sha256sum --check
    mv "$work/runtime" "$runtime"
fi
printf '%s  %s\n' "$digest" "$runtime" | sha256sum --check

app=$work/DenseNotes.AppDir
sh packaging/install-linux.sh "$app" /usr
install -Dm644 packaging/appimage/NOTICES.txt \
    "$app/usr/share/doc/dense-notes/APPIMAGE-NOTICES.txt"
ln -s usr/bin/dense-notes "$app/AppRun"
ln -s usr/share/applications/app.densenotes.desktop "$app/app.densenotes.desktop"
ln -s usr/share/icons/hicolor/scalable/apps/app.densenotes.svg "$app/app.densenotes.svg"
ln -s usr/share/icons/hicolor/192x192/apps/app.densenotes.png "$app/.DirIcon"

mksquashfs "$app" "$work/filesystem" -processors 2 -comp zstd -b 1M -Xcompression-level 19 -noappend -all-root -no-progress
cat "$runtime" "$work/filesystem" > "$work/image"
chmod 755 "$work/image"
mv "$work/image" "out/DenseNotes-$arch.AppImage"
if [ -e out/DenseNotes.AppDir ]; then
    mv out/DenseNotes.AppDir "$work/previous"
fi
mv "$app" out/DenseNotes.AppDir
echo "Built out/DenseNotes-$arch.AppImage"
