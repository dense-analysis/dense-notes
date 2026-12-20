# Dense Notes development rules

These instructions apply throughout this repository.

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

## Attribution and verification

- Keep the complete upstream AGPL text intact. Credit Standard Notes and
  its contributors for retained material, Dense Notes contributors for new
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
