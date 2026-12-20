#!/bin/sh
set -eu

# The same file layout is used for a user install and the AppImage's /usr.
destdir=$1
prefix=$2
case $prefix in
    /*) ;;
    *) echo "PREFIX must be absolute" >&2; exit 1 ;;
esac
root=$destdir$prefix
desktop=$root/share/applications/app.densenotes.desktop
icons=$root/share/icons/hicolor
install -Dm755 out/dense-notes "$root/bin/dense-notes"
install -Dm644 packages/icons/logo.svg "$icons/scalable/apps/app.densenotes.svg"
install -Dm644 packages/mobile/android/app/src/main/res/drawable-nodpi/ic_launcher.png \
    "$icons/192x192/apps/app.densenotes.png"
install -Dm644 packaging/app.densenotes.desktop "$desktop"
if [ "$prefix" != /usr ]; then
    # A user's local bin directory may be absent from the desktop's PATH.
    exe=$(printf '%s' "$prefix/bin/dense-notes" | sed 's/%/%%/g')
    desktop-file-edit --set-key=Exec --set-value="\"$exe\"" "$desktop"
fi
desktop-file-validate "$desktop"
install -Dm644 -t "$root/share/doc/dense-notes" LICENSE NOTICE licenses/THIRD-PARTY.txt
