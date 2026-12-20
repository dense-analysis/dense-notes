# Dense Notes

Dense Notes is an offline Markdown notebook for Linux, Windows, macOS and
Android. You can keep your notes on one device or sync them directly to
your own Git repository over SSH. Google Drive backups are optional.
Writing needs no account, service or subscription.

![Dense Notes with an image, tasks and a table](docs/desktop.png)

## Write your first note

Choose a notebook password and save it in your password manager. Use the
same password on every device. Dense Notes remembers the unlock on each
device with secure storage. **There is no password reset.**

Choose **+**, enter a title and write in the body. Type `_italic_` or
`**bold**` to see the formatting as you write. Changes save locally.
Choose **Checklist**, type a task and press Enter for the next one.
Choose **Table** or paste a table, then edit its cells directly.
Drop in an image or choose **… → Insert image**.

On desktop, browse tags on the left, search notes in the middle and edit
on the right. On Android, tap a note to open it and use Back for the list.

Dense Notes encrypts notes on the device, in new Git commits and in
automatic backups. **Manual plaintext exports are readable by anyone.**
Older commits and backups can also contain plaintext.
Read the [upgrade guide](docs/sync.md#protect-your-notes) before syncing.

## Guides

- [Write, paste and organize notes](docs/writing.md)
- [Set up Git, back up to Drive and restore notes](docs/sync.md)
- [Build and install the native apps](docs/build.md)
- [Explore the implementation and project history](docs/implementation.md)
- [Run the tests and review platform results](docs/verification.md)

## Origin and license

Dense Notes is an independent fork of [Standard Notes][upstream].
Copyright © 2026 Dense Analysis. Original Standard Notes material
© Standard Notes and its contributors. The Free Software Foundation holds
the copyright on the [AGPL version 3 license document](LICENSE).

See [NOTICE](NOTICE), the [third-party notices](licenses/THIRD-PARTY.txt)
or **Settings → Credits and license** in either app.

[upstream]: https://github.com/standardnotes/app
