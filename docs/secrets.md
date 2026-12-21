# Secret handling

Use the [setup and recovery guide](sync.md#protect-your-notes) before
moving a notebook. These changes preserve the on-disk format, passwords,
Git history, OS credential identifiers and existing automatic unlock.
Keep the password in a password manager even if a device opens the
notebook automatically. A missing wallet entry requires that password.

## Ownership

[SecretString](../packages/secret/secret.go) owns mutable bytes. Use
`Build` to fill them directly, `Take` to copy and erase a transfer buffer
or `New` when the caller must retain its bytes. Only use `FromString` at
an interface that already returns immutable text. Immediately arrange
`Destroy` on every return path. Copying a value shares the same storage
and revocation. Use `Clone` for an independent owner.

- Borrow bytes inside `WithBytes`. Never retain the slice, mutate it or
  reenter the same object from the callback. `Destroy` waits for an
  active callback and makes all further borrows fail.
- `WithString` creates a copy that Go cannot reliably erase. Restrict
  that call to the final API requiring text.
- Formatting, text marshaling and JSON serialization redact the value.
  Borrowed bytes, decoded structures and native objects do not inherit
  that protection. Never log request objects or pass through diagnostics
  that can quote a private key, signed URL or access token.
- Failure and panic during construction release the allocation. Runtime
  cleanup is a last resort if an owner becomes unreachable.

## Password lifetime

The desktop copies the native entry into protected storage before
starting the unlock worker. It clears the form on submission or close.
Pipe input uses one bounded mutable buffer, including any bytes read
past the first line. On Android, the password stays in the system
Autofill fields until submission completes. The app encodes directly
from editable text and clears its working arrays and the submitted
fields. The one-use Kotlin wrapper wipes its bytes even on failure.

The book owns one independent session password. Argon2id needs it when
another device's Git branch uses a different salt. The app clears the
derived bytes after creating the AES cipher. It releases the session
password on failed opening and on close. A concurrent Git derivation
finishes using its borrow before destruction can proceed.

Automatic unlock still uses a separate random device key. A successful
unlock decrypts the local record into protected memory. Android Keystore
wraps the borrowed key through a synchronous callback. The desktop OS
wallet exchanges binary values. Neither gets the notebook password.
An unusable credential returns to the existing manual recovery form.

## Memory protection and limits

On Linux, Android and macOS, the Go core requests anonymous private
pages and locks them against swapping. Linux and Android request
[core dump and fork exclusions][madvise]. macOS requests zeroing of
[remaining wired pages][xnu] on teardown. On Windows, the app requests
[locked pages][virtual] and [exclusion from error reports][wer]. It
removes access to idle pages on all four systems and restores access
only for use and cleanup. It clears the data before releasing storage.

These are best efforts. Locked memory quotas, older kernels and OS
policies can prevent individual protections. A failed mapping falls
back to a mutable buffer that is still explicitly cleared. Packaged
Linux amd64 and arm64 builds additionally enable Go's experimental
[temporary storage erasure][runtime] for scoped work by default.

The OS, UI toolkit, password manager, keyboard, clipboard, JNI, D-Bus,
SSH signer, crypto implementation and HTTP stack can keep other copies.
The app clears the private key input after parsing and discards Drive
access tokens and LFS credentials after each job. Desktop browser sign-in
stores an encrypted refresh grant in a local `drive-<uuid>.oauth` file
outside `notes/`. Android leaves token management to the system. The OS
can supply immutable strings. HTTP headers and signed URLs also
require ordinary text at the network boundary. Password protection
cannot hide an unlocked session, the search index, decrypted note text
or exported files from someone with access to the running process.

[madvise]: https://man7.org/linux/man-pages/man2/madvise.2.html
[xnu]: https://github.com/apple-oss-distributions/xnu/blob/main/bsd/sys/mman.h
[virtual]: https://learn.microsoft.com/en-us/windows/win32/api/memoryapi/
[wer]: https://learn.microsoft.com/en-us/windows/win32/api/werapi/
[runtime]: https://go.dev/doc/go1.26
