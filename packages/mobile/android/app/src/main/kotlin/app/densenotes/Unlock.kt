package app.densenotes

import android.content.Context
import android.graphics.Color
import android.text.InputType
import android.view.Gravity
import android.view.KeyEvent
import android.view.autofill.AutofillManager
import android.view.inputmethod.EditorInfo
import android.widget.LinearLayout
import android.widget.ScrollView

internal class Unlock(context: Context, private val setup: Boolean, private val open: (String) -> Unit) :
    ScrollView(context) {

    private fun field(id: Int, hint: String) = context.field("", hint).apply {
        this.id = id
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD
        isSaveEnabled = false
        importantForAutofill = IMPORTANT_FOR_AUTOFILL_YES
        // AndroidX HintConstants.AUTOFILL_HINT_NEW_PASSWORD, without an extra dependency.
        setAutofillHints(if (setup) "newPassword" else AUTOFILL_HINT_PASSWORD)
        imeOptions = EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING or EditorInfo.IME_ACTION_DONE
    }

    private val password = field(R.id.password, if (setup) "New password" else "Password")
    private val confirm = if (setup) field(R.id.confirm_password, "Confirm password") else null
    private val status = context.label("", 15, danger)
    private val button = context.button(if (setup) "Encrypt notes" else "Unlock", ::submit)
    val encrypting get() = setup && !button.isEnabled

    init {
        isFillViewport = true
        val form = context.column().apply {
            gravity = Gravity.CENTER_VERTICAL
            pad(24, 24)
            addView(context.label(if (setup) "Protect your notes" else "Unlock Dense Notes", 24, bold = true))
            if (setup) {
                addView(context.label("Use at least 12 characters and the same password on all synced devices. " +
                    "Save it in a password manager. There is no password reset.", 16).apply { pad(0, 12) })
                addView(context.label("This encrypts existing notes on this device. Earlier backups and Git history " +
                    "may still contain readable copies.", 14, neutral).apply { pad(0, 6) })
                password.imeOptions = EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING or EditorInfo.IME_ACTION_NEXT
                password.nextFocusForwardId = R.id.confirm_password
            }
            addView(context.label("After unlocking, this device will open your notes automatically. " +
                "You can forget the saved unlock in Settings.", 14, neutral).apply { pad(0, 6) })
            for (input in listOfNotNull(password, confirm)) {
                addView(input, LinearLayout.LayoutParams(-1, -2).apply { topMargin = context.dp(12) })
            }
            status.pad(0, 8)
            status.accessibilityLiveRegion = ACCESSIBILITY_LIVE_REGION_POLITE
            addView(status)
            button.background = context.rounded(blue)
            button.setTextColor(Color.WHITE)
            addView(button)
        }
        addView(form)
        (confirm ?: password).setOnEditorActionListener { _, action, event ->
            when {
                event?.keyCode == KeyEvent.KEYCODE_ENTER || event?.keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER -> {
                    if (event.action == KeyEvent.ACTION_DOWN && event.repeatCount == 0) submit()
                    true
                }
                action == EditorInfo.IME_ACTION_DONE -> { submit(); true }
                else -> false
            }
        }
        password.requestFocus()
    }

    private fun submit() {
        if (!button.isEnabled) return
        val secret = password.text.toString()
        if (secret.isBlank() || (setup && secret.codePointCount(0, secret.length) < 12)) {
            showError(if (setup) "Use at least 12 characters." else "Enter your notes password.")
            return
        }
        if (confirm != null && secret != confirm.text.toString()) {
            status.setText(R.string.password_mismatch)
            confirm.requestFocus()
            confirm.selectAll()
            return
        }
        setBusy(true)
        status.setTextColor(neutral)
        status.text = if (setup) "Encrypting notes…" else "Unlocking…"
        open(secret)
    }

    private fun setBusy(busy: Boolean) {
        password.isEnabled = !busy
        confirm?.isEnabled = !busy
        button.isEnabled = !busy
    }

    fun commitAutofill() {
        // Disabled EditTexts can omit their autofill value. Commit before detaching the form.
        setBusy(false)
        context.getSystemService(AutofillManager::class.java)?.commit()
    }

    fun showError(message: String) {
        setBusy(false)
        status.setTextColor(danger)
        status.text = message
        password.requestFocus()
        password.selectAll()
    }
}
