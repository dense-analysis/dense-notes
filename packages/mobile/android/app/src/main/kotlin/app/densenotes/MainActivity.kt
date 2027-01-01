package app.densenotes

import android.annotation.SuppressLint
import android.app.Activity
import android.app.AlertDialog
import android.content.ContentResolver
import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.ParcelFileDescriptor
import android.view.KeyEvent
import android.view.View
import android.view.WindowInsets
import android.view.autofill.AutofillManager
import android.view.inputmethod.InputMethodManager
import android.widget.FrameLayout
import android.window.OnBackInvokedDispatcher
import mobile.Client
import mobile.ImportProgress
import mobile.Mobile
import org.json.JSONObject
import java.util.concurrent.Executors

// Serialize unlock, device key saving, import and close across recreation.
private val opener = Executors.newSingleThreadExecutor()

// Keep the provider's descriptor open while Go borrows it. No ZIP contents
// need to cross the binding or be copied to a plaintext file.
internal fun Client.importFrom(source: ParcelFileDescriptor, progress: (Long, Long) -> Unit): String =
    importPlaintext(source.fd.toLong(), ImportProgress { done, total -> progress(done, total) })

class MainActivity : Activity() {
    internal val edits = SessionEdits()
    internal val export = PlaintextExport(this)
    @Volatile
    internal var importStatus: String? = null
        private set
    internal lateinit var client: Client
        private set
    private val savedUnlock by lazy { DeviceUnlock(applicationContext) }
    private var retryUnlockSave = false
    private lateinit var root: FrameLayout
    private lateinit var list: NoteList
    private val page get() = root.getChildAt(0)
    private var historyEditor: Editor? = null
    private val handler = Handler(Looper.getMainLooper())
    private var resumed = false
    private var pendingShare: Intent? = null
    private var shareOrigin: View? = null
    private var pendingPick: Pair<Int, Intent>? = null

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        root = FrameLayout(this).apply {
            // Keep plaintext fields out of Android's saved view hierarchy.
            isSaveFromParentEnabled = false
            // Repaint behind every page, including on older Android renderers
            // that can retain parts of the previous frame on navigation.
            setBackgroundColor(Color.WHITE)
        }
        if (Build.VERSION.SDK_INT >= 30) {
            if (Build.VERSION.SDK_INT < 35) {
                @Suppress("DEPRECATION")
                window.setDecorFitsSystemWindows(false)
            }
            var keyboardVisible = false
            root.setOnApplyWindowInsetsListener { view, insets ->
                val visible = insets.isVisible(WindowInsets.Type.ime())
                if (keyboardVisible && !visible) (page as? Editor)?.keyboardHidden()
                keyboardVisible = visible
                val bounds = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.ime() or
                    WindowInsets.Type.displayCutout())
                view.setPadding(bounds.left, bounds.top, bounds.right, bounds.bottom)
                WindowInsets.CONSUMED
            }
        }
        setContentView(root)
        if (Build.VERSION.SDK_INT >= 33) {
            onBackInvokedDispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT, ::goBack)
        }

        val fresh = state == null && intent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY == 0
        pendingShare = lastNonConfigurationInstance as? Intent
            ?: intent.takeIf { (fresh || state?.getBoolean("pendingShare") == true) && it.isShare() }
        prompt(state)
    }

    private fun prompt(state: Bundle?, error: String? = null) {
        opener.execute {
            val blockCapture = Mobile.screenCaptureBlocked(filesDir.absolutePath)
            val setup = runCatching { Mobile.needsSetup(filesDir.absolutePath) }
            val remembered = if (error == null && setup.getOrNull() == false) {
                savedUnlock.openIfSaved(filesDir.absolutePath)
            } else null
            handler.post {
                if (isDestroyed || isFinishing) {
                    remembered?.close()
                    return@post
                }
                window.setCaptureBlocked(blockCapture)
                if (remembered != null) {
                    client = remembered
                    showNotes(state)
                    return@post
                }
                val create = setup.getOrElse {
                    AlertDialog.Builder(this).setTitle("Could not open notes").setMessage(it.message)
                        .setPositiveButton("Close") { _, _ -> finish() }.setCancelable(false).privateDialog().show()
                    return@post
                }
                val form = Unlock(this, create) { password -> open(state, password, create) }
                root.removeAllViews()
                root.addView(form)
                if (error != null) form.showError(error)
            }
        }
    }

    private fun open(state: Bundle?, password: SecretString, setup: Boolean) {
        opener.execute {
            val result = runCatching {
                password.consume {
                    Mobile.open(filesDir.absolutePath, it, setup)
                }
            }
            val saved = result.getOrNull()?.let { savedUnlock.remember(filesDir.absolutePath, it) } == true
            handler.post {
                if (isDestroyed || isFinishing) {
                    result.getOrNull()?.close()
                    return@post
                }
                val form = page as Unlock
                client = result.getOrElse {
                    getSystemService(AutofillManager::class.java)?.cancel()
                    form.clearSecrets()
                    val error = it.message ?: "Could not open notes"
                    // Setup can fail after writing the vault. Retry as an unlock in that case.
                    if (setup) prompt(state, error) else form.showError(error)
                    return@post
                }
                form.commitAutofill()
                retryUnlockSave = !saved
                showNotes(state, created = setup)
                if (!saved) message("Could not save the device key. Keep your password for the next launch.")
            }
        }
    }

    private fun showNotes(state: Bundle?, created: Boolean = false) {
        window.setCaptureBlocked(JSONObject(client.settings()).optBoolean("BlockScreenCapture"))
        root.importantForAutofill = View.IMPORTANT_FOR_AUTOFILL_NO_EXCLUDE_DESCENDANTS
        list = NoteList(this, client, { show(Editor(this, it)) }) {
            show(Preferences(this, JSONObject(client.settings())))
        }
        val draft = state?.getString("settings")
        when {
            created -> show(Preferences(this, JSONObject(client.settings()), firstRun = true))
            draft != null -> show(Preferences(this, JSONObject(draft), state.getBoolean("setupGit")))
            else -> {
                show(list)
                if (state != null) Editor.restore(this, state)?.let(::show)
            }
        }
        pendingPick?.let { (code, data) -> deliverPick(code, data) }
        pendingPick = null
        pendingShare?.let(::receive)
        if (resumed) handler.post(poll)
    }

    internal fun show(view: View) {
        ((shareOrigin ?: page) as? Preferences)?.discard()
        shareOrigin = null
        historyEditor = if (view is VersionPicker) page as? Editor else null
        display(view)
    }

    private fun display(view: View) {
        getSystemService(InputMethodManager::class.java).hideSoftInputFromWindow(root.windowToken, 0)
        root.removeAllViews()
        root.addView(view)
        refresh()
    }

    internal fun goBack() {
        when (val current = page) {
            is ImageSharePicker -> cancelShare()
            is VersionPicker -> current.goBack()
            is Editor -> if (current.flush()) show(list)
            is Preferences -> {
                show(list)
                if (current.firstRun) pendingShare?.let(::receive)
            }
            is NoteList -> current.goBack()
            is Unlock -> if (current.creating) message("Please wait while your notebook is created.")
        }
    }

    // Include a note rendered with no focused EditText. Selection and the
    // keyboard should not determine which edits are available to undo.
    override fun dispatchKeyEvent(event: KeyEvent): Boolean {
        val editor = page as? Editor
        val redo = event.historyShortcut()
        if (editor == null || redo == null) return super.dispatchKeyEvent(event)
        if (event.action == KeyEvent.ACTION_DOWN) editor.move(redo)
        return true
    }

    // Android 13 and later invoke the predictive back callback installed in onCreate.
    @SuppressLint("GestureBackNavigation")
    @Deprecated("Legacy system back on Android 9–12")
    override fun onBackPressed() = goBack()

    private fun refresh() {
        val status = JSONObject(client.status())
        when (val current = page) {
            is NoteList -> current.refresh(status)
            is Preferences -> current.refresh(status)
            is Editor -> current.refresh(status)
        }
    }

    private val poll = object : Runnable {
        override fun run() {
            refresh()
            handler.postDelayed(this, 1000)
        }
    }

    override fun onResume() {
        super.onResume()
        resumed = true
        if (!::client.isInitialized) return
        handler.post(poll)
        if (retryUnlockSave) {
            // Keep the password out of memory. The open notebook can issue
            // another device key after a transient Keystore or write failure.
            retryUnlockSave = false
            opener.execute {
                val saved = savedUnlock.remember(filesDir.absolutePath, client)
                handler.post { retryUnlockSave = !saved }
            }
        }
    }

    override fun onPause() {
        resumed = false
        handler.removeCallbacks(poll)
        (page as? Editor)?.flush()
        super.onPause()
    }

    override fun onDestroy() {
        // A replacement activity waits on the same worker. Let an already
        // submitted unlock finish and save its Keystore entry across rotation.
        (page as? Unlock)?.clearSecrets(discardPending = !isChangingConfigurations)
        if (isFinishing) ((shareOrigin ?: page) as? Preferences)?.discard()
        if (::client.isInitialized) opener.execute { client.close() }
        super.onDestroy()
    }

    // A share delivered to a running activity can differ from the launch
    // intent. Keep it in memory across recreation, never in the state Bundle.
    override fun onRetainNonConfigurationInstance(): Any? = pendingShare

    override fun onSaveInstanceState(out: Bundle) {
        out.putBoolean("pendingShare", pendingShare === intent)
        val current = shareOrigin ?: page
        if (current is Preferences) {
            out.putString("settings", current.draft().toString())
            out.putBoolean("setupGit", current.firstRun)
        }
        // Save the original navigation position, never a preview snapshot.
        (historyEditor ?: current as? Editor)?.saveState(out)
        super.onSaveInstanceState(out)
    }

    @Deprecated("The Android platform routes document picker results here")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        super.onActivityResult(requestCode, resultCode, data)
        if (resultCode != RESULT_OK || data == null) return
        // Results can arrive before the recreated activity has unlocked
        // the notebook and restored the editor or settings screen.
        if (::client.isInitialized) deliverPick(requestCode, data)
        else pendingPick = requestCode to data
    }

    private fun deliverPick(requestCode: Int, data: Intent) {
        if (requestCode == IMAGE) {
            val clip = data.clipData
            val uris = if (clip == null) listOfNotNull(data.data)
                else (0 until clip.itemCount).mapNotNull { clip.getItemAt(it).uri }
            (page as? Editor)?.pickedImages(uris) ?: message("Open the note and choose the image again.")
        } else data.data?.let { (page as? Preferences)?.picked(requestCode, it) }
    }

    internal fun importNotes(uri: Uri) {
        if (importStatus != null) return
        require(uri.scheme == ContentResolver.SCHEME_CONTENT) { "Choose a plaintext ZIP document." }
        importStatus = "Checking ZIP…"
        val resolver = applicationContext.contentResolver
        opener.execute {
            val result = runCatching {
                // Provider exceptions can disclose private URLs.
                val input = try {
                    resolver.openFileDescriptor(uri, "r")
                } catch (_: Exception) {
                    null
                } ?: error("Cannot read the selected ZIP. Check access and try again.")
                input.use {
                    client.importFrom(it) { done, total -> importStatus = "Importing $done of $total notes…" }
                }
            }
            handler.post {
                importStatus = null
                if (isDestroyed || isFinishing) return@post
                refresh()
                AlertDialog.Builder(this).setTitle(if (result.isSuccess) "Import complete" else "Import failed")
                    .setMessage(result.getOrElse { it.message ?: "Could not import this ZIP." })
                    .setPositiveButton("OK", null).privateDialog().show()
            }
        }
    }

    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        if (intent.isShare()) receive(intent)
    }

    private fun Intent.isShare() = action == Intent.ACTION_SEND || action == Intent.ACTION_SEND_MULTIPLE

    private fun receive(intent: Intent) {
        // Finish both setup screens before opening a share or replacing its draft.
        if (!::client.isInitialized || (page as? Preferences)?.firstRun == true) {
            pendingShare = intent
            return
        }
        cancelShare()
        if ((page as? Editor)?.flush() == false) return
        if (intent.type?.startsWith("image/") == true) {
            val uris = intent.sharedImages()
            if (uris.isEmpty()) {
                message("Cannot read this share. Share the image file again.")
                return
            }
            pendingShare = intent
            shareOrigin = page
            display(ImageSharePicker(this, client, uris, ::cancelShare) { note, paths ->
                pendingShare = null
                val editor = Editor(this, note)
                editor.appendImages(paths)
                show(editor)
            })
            return
        }
        if (intent.action != Intent.ACTION_SEND) return
        val plain = intent.getCharSequenceExtra(Intent.EXTRA_TEXT)?.toString().orEmpty()
        val html = intent.getStringExtra(Intent.EXTRA_HTML_TEXT) ?: if (intent.type == "text/html") plain else ""
        val text = Mobile.paste(plain, html)
        if (text.isBlank()) return
        val note = JSONObject(client.create("")).put("Text", text)
            .put("Title", intent.getStringExtra(Intent.EXTRA_SUBJECT).orEmpty())
        AlertDialog.Builder(this).setTitle("Add shared text to your notes?")
            .setMessage(Mobile.plain(text).take(180))
            .setNegativeButton("Cancel", null)
            .setPositiveButton("Add note") { _, _ -> show(Editor(this, note)) }
            .privateDialog().show()
    }

    private fun cancelShare() {
        pendingShare = null
        val previous = shareOrigin ?: return
        shareOrigin = null
        display(previous)
    }
}
