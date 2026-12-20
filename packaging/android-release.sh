#!/bin/sh
set +x
set -eu

# Keep signing credentials out of the Go and Gradle build environments.
unset store store_password key_alias key_password
store=${ANDROID_KEYSTORE_BASE64-}
store_password=${ANDROID_KEYSTORE_PASSWORD-}
key_alias=${ANDROID_KEY_ALIAS-}
key_password=${ANDROID_KEY_PASSWORD-}
unset ANDROID_KEYSTORE_BASE64 ANDROID_KEYSTORE_PASSWORD ANDROID_KEY_ALIAS ANDROID_KEY_PASSWORD

if [ -z "$store$store_password$key_alias$key_password" ]; then
    echo "TEST ONLY. A fresh signing key prevents updates across builds." >&2
    variant=trial
    task=:app:assembleTrial
    app=app.densenotes.testbuild
    apk=out/dense-notes-android-test-only.apk
elif [ -n "$store" ] && [ -n "$store_password" ] && [ -n "$key_alias" ] && [ -n "$key_password" ]; then
    variant=release
    task=:app:assembleRelease
    app=app.densenotes
    apk=out/dense-notes-android.apk
else
    echo "Set all four Android signing credentials or leave all four empty." >&2
    exit 1
fi

tools=${ANDROID_HOME:?Set ANDROID_HOME to the Android SDK}/build-tools/36.0.0
android=packages/mobile/android
make android-bind
(cd "$android" && ./gradlew --max-workers=3 "$task")

umask 077
work=$(mktemp -d /tmp/dense-notes-sign.XXXXXXXX)
trap 'rm -rf "$work"' EXIT
trap 'exit 1' HUP INT TERM
unsigned="$android/app/build/outputs/apk/$variant/app-$variant-unsigned.apk"
"$tools/aapt" dump badging "$unsigned" > "$work/badging"
grep -F "package: name='$app' " "$work/badging"
grep -Fx "native-code: 'arm64-v8a' 'x86_64'" "$work/badging"
"$tools/zipalign" -P 16 4 "$unsigned" "$work/aligned.apk"

if [ "$variant" = trial ]; then
    key_alias=test-only
    store_password=$(head -c 24 /dev/urandom | base64)
    key_password=$store_password
    STORE_PASSWORD=$store_password keytool -genkeypair -keystore "$work/keystore" \
        -storepass:env STORE_PASSWORD -keypass:env STORE_PASSWORD -alias "$key_alias" \
        -keyalg RSA -keysize 3072 -validity 365 -dname "CN=Dense Notes TEST ONLY"
else
    printf '%s' "$store" | base64 -d > "$work/keystore"
fi

# apksigner includes the private key alias in its error messages.
if ! STORE_PASSWORD=$store_password KEY_PASSWORD=$key_password "$tools/apksigner" sign \
    --ks "$work/keystore" --ks-key-alias "$key_alias" \
    --ks-pass env:STORE_PASSWORD --key-pass env:KEY_PASSWORD \
    --debuggable-apk-permitted false --v4-signing-enabled false \
    --out "$work/signed.apk" "$work/aligned.apk" 2>/dev/null; then
    echo "APK signing failed. Check the keystore, key alias and both passwords." >&2
    exit 1
fi
"$tools/zipalign" -c -P 16 4 "$work/signed.apk"
"$tools/apksigner" verify --verbose "$work/signed.apk"
install -m 644 "$work/signed.apk" "$apk"
echo "Built $apk"
