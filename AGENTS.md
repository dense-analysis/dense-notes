# Dense Notes development rules

These instructions apply throughout this repository.

## Commits

- Use Conventional Commit style.
- Offer a patch and a matching commit message for each proposed commit.
  Save both files in `.ignored/` at the repository root.
- Check the working tree and index before giving commands. For edits already
  in the working tree, use `git apply --cached` to stage only the patch.
  Verify it first with `git apply --cached --check`. Use `git apply --index`
  only when the edits still need to be applied to both the files and index.
- Write the exact staging and `git commit -F` commands in chat using the
  paths in `.ignored/`. If the patch is already staged, skip the apply step.
  Keep unrelated staged changes out of the proposed commit.

## Documentation

- Keep every Markdown source line at or below 80 characters, including
  headings, lists, tables, code blocks and link definitions. Wrap prose at
  word boundaries. Use short relative links and split long examples.
- Write or update Markdown files under `docs/` as you work. Document changes
  to behavior, setup, architecture and recovery in the relevant guide.
  Record what you tested, the results and any limits on verification.
- Keep the root `README.md` short and useful to people trying the app.
  Update it sparingly when the introduction, quick start, essential warnings
  or links change. Put technical details and work history in `docs/`.
- Run `make docs-check` in the checkout and verify the affected links.

## Native clients

- Support Linux, Windows, macOS and Android. Exclude iOS. Use Go for the
  desktop application and compile the same Go core for Android. Keep Kotlin
  confined to Android views and platform integration. Avoid handwritten Java.
- Do not introduce JavaScript, TypeScript, V8, Node, Electron, React Native,
  WebViews, browser runtimes or web build steps.
- Keep the Standard Notes three-pane workflow with native navigation between
  panes on small screens. Do not add accounts, subscription gates, license
  fees, analytics or Standard Notes services.
- Store and render GitHub Flavored Markdown, including tables, task
  checkboxes, strikethrough and autolinks. Convert HTML on paste. Strip
  arbitrary fonts, colors, styles, scripts and other presentation markup.
  Preserve plain Markdown. Keep all editor features available without payment.
- Open notes in an editable formatted view. Use one surface with an optional
  Markdown source mode. Keep text cursors visible, tags easy to change and
  checklist progress visible in the note list. Avoid rebuilding the editor
  on resize. Keep settings compact on all platforms.
- Keep notes in Trash for 30 days by default. Allow users to set retention
  to any whole number of days from 10 up. Preserve the grace period for
  older notes without a trash date.
- Keep the Linux app ID, desktop entry and icon in sync. Support AppImage
  builds and exercise native Wayland behavior when changing the Linux UI.

## Storage and networking

- Keep every note usable offline. Save locally before any network operation.
  Do not require an account, repository or backup provider to start, edit,
  search or reopen notes.
- The only two-way sync is a direct connection from the client to the user's
  Git repository over SSH with key authentication and host key verification.
  No application server, localhost service, relay or sync web API. Never put
  keys, credentials or local settings into notes, commits or backups.
  Preserve both versions on concurrent edits. Never force push.
- Google Drive is an optional, automatic, one-way backup. Never fetch notes
  from it or use it for conflict resolution. Isolate retries and failures so
  they cannot interrupt local editing or Git sync.
- Keep SSH trust checks automatic. Stop on a changed key. Use system Google
  sign-in or a Drive file or folder picker without command-line setup.

## Attribution and verification

- Keep the complete upstream AGPL text intact. Credit Standard Notes and
  its contributors for retained material, Dense Analysis for new
  work and the Free Software Foundation for the license document. Keep
  `NOTICE`, third-party acknowledgements and offline credits in both clients
  accurate when modifying or redistributing the app.
- Test the shared logic with Go tests. Build and exercise both clients when
  changing shared behavior. Check offline restart, Git over SSH, conflict
  preservation, backup failure, Markdown paste and rendering. Use temporary
  repositories and test identities for integration checks. Never publish
  user notes or keys for testing.
- Use available subagents in parallel for independent parts of substantial
  work, with disjoint file ownership. Reconcile and verify the result.
