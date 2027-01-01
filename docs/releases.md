# Versioned releases

**1.6.0** adds **Check all** and **Uncheck all** to the
[Tasks menu](writing.md#make-a-checklist) on desktop and Android.
When you [create a notebook](sync.md#protect-your-notes), you can fill
both password fields with one paste on desktop or Autofill on Android.
You can then set up Git sync or skip it and start writing offline.

Local Android and macOS packages use build 10. To keep the notebook on
Android, install the update over the existing app with the same application
ID and signing key. Tagged builds follow the
[release build sequence](#publish-and-recover).

Pushing a new tag such as `1.6.0` or `v1.6.0` starts the
[Release workflow](../.github/workflows/release.yml) on GitHub. A tag
such as `v1.2.3-rc.1` produces a prerelease. Use three numeric components
with no leading zeros and an optional prerelease suffix. Build metadata
such as `+build.7` is unsupported. Branch pushes, tag updates and tag
deletions do not publish releases.

## Download the app

Open **Releases** in the repository and choose a file for your system.
Each name starts with `DenseNotes-` and the version, without a leading `v`.

| System | Filename ending | How to run |
| --- | --- | --- |
| Linux x86-64 | `linux-x86_64.AppImage` | Make executable and open |
| Linux ARM64 | `linux-aarch64.AppImage` | Make executable and open |
| macOS 12+ | `macos-universal.zip` | Extract and move the app to Applications |
| Windows x64 | `windows-x64.zip` | Extract and run `dense-notes.exe` |
| Android 9+ | `android.apk` | Open on an ARM64 or x86-64 device |

**Check the Android filename before installing.** If it ends in
`android-test-only.apk`, read [Android signing](#android-signing) first.

Linux builds use Ubuntu 24.04 and the system graphics libraries. To run
without FUSE, see [AppImage instructions](build.md#build-a-linux-appimage).
The Mac ZIP includes both Intel and Apple silicon code. The app uses the
[Go 1.26 minimum macOS version][darwin]. The Mac signature is ad hoc and
the app has no notarization. Windows builds are unsigned. Both systems
may display a security warning or block launch.

Compare the SHA-256 digest of your download with its entry in `SHA256SUMS`.
On Linux use `sha256sum FILE`, on macOS use `shasum -a 256 FILE` and in
PowerShell use `Get-FileHash FILE -Algorithm SHA256`.

[darwin]: https://go.dev/doc/go1.26#darwin

## Android signing

For upgradable releases, use the same private signing key every time.
Keep a secure backup. Configure these four repository secrets under
**Settings → Secrets and variables → Actions** before pushing the first
release tag.

| Secret | Value |
| --- | --- |
| `ANDROID_KEYSTORE_BASE64` | Base64 of the complete keystore file |
| `ANDROID_KEYSTORE_PASSWORD` | Keystore password |
| `ANDROID_KEY_ALIAS` | Signing key alias in that keystore |
| `ANDROID_KEY_PASSWORD` | Signing key password |

To create a new key with JDK 21, run this outside the repository.
Use an existing key if you already have users on a signed release.

```sh
keytool -genkeypair -keystore dense-notes.p12 -storetype PKCS12 \
  -alias dense-notes -keyalg RSA -keysize 3072 -validity 10000
```

For this keystore, use `dense-notes` as the alias and enter the same
password for both secrets. With an authenticated GitHub CLI, you can
send the encoded file directly to the repository secret. Replace
`OWNER/REPO` with the release repository.

```sh
base64 < dense-notes.p12 | tr -d '\n' | \
  gh secret set ANDROID_KEYSTORE_BASE64 --repo OWNER/REPO
```

The [signing script](../packaging/android-release.sh) builds a
non-debuggable APK and verifies its signature, alignment and both native
architectures. The same environment variables work with
`make android-release` on Linux.

- All four secrets produce `app.densenotes`. Updating a previous install
  requires a matching signing key and a higher Android version code.
- With no secrets, each build generates a disposable key and produces
  `app.densenotes.testbuild`. This can coexist with the regular app.
  A new test build cannot update the previous one. **Sync or export
  your notes before uninstalling.** Uninstalling erases the app's local
  data. Keep [plaintext exports](sync.md#export-all-notes-as-plaintext)
  private.
- Partial credentials or signing errors stop the build.

## Publish and recover

Restrict release tags and changes to the workflow to trusted maintainers.
Tagged code runs with access to the configured signing secrets. Check the
[native client tests](../.github/workflows/native.yml) before tagging.
To test every platform on a release candidate, run **Native clients**
manually on its branch. A version tag starts only the release workflow.
Publication does not wait for a branch run to pass.

Five parallel jobs build in temporary checkouts. The tag sets the offline
notice, Android version name and numeric Mac version. The Android version
code and Mac build number start at 4 and use the workflow run number
plus three. Rerunning the same workflow run keeps the number. Preserve this
sequence when migrating the workflow or repository.

We verified the first official version, 1.0.0, on an Android 9 emulator.
The debug signing certificates matched and app data survived the local
upgrade from build 2 to build 3.

For 1.6.0, `bash packaging/check-release.sh` checked the local versions
and simulated the first two release runs in a temporary directory. It
verified build 4 for `v1.0.0` and build 5 for `1.1.0`. We also ran
[`stamp-release.sh`](../packaging/stamp-release.sh) on copies of the
package files. Both `1.6.0` and `v1.6.0` produced build 11 for a simulated
eighth run. Neither script publishes a tag or release.

The publishing job alone has write access to repository contents. It checks
for five nonempty downloads, generates checksums and verifies that the tag
still points to the built commit. It uses [GitHub CLI][create] to publish
the files and generated release notes. No separate publishing token is
needed.

For a transient failure, inspect the failing job in **Actions** and rerun
it. If an upload left a draft, inspect it and remove the incomplete draft
before retrying. For source changes, use a fresh version tag. The workflow
does not replace published releases.

[create]: https://cli.github.com/manual/gh_release_create
