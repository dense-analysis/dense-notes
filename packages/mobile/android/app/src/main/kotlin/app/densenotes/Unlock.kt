package app.densenotes

import android.content.Context
import android.graphics.Color
import android.text.InputType
import android.view.Gravity
import android.view.KeyEvent
import android.view.autofill.AutofillManager
import android.view.autofill.AutofillValue
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.ScrollView
import java.nio.CharBuffer
import java.nio.charset.CharacterCodingException

private class PasswordInput(context: Context) : EditText(context, null, 0, R.style.PasswordField) {
    var partner: PasswordInput? = null
    private var automatic = false

    init {
        // A manual edit protects this field from the next fill of its partner.
        watch { automatic = false }
    }

    override fun autofill(value: AutofillValue) {
        if (!isEnabled || !value.isText) return
        fillFromService(value)
        val other = partner ?: return
        if (other.isEnabled && (other.text.isEmpty() || other.automatic)) other.fillFromService(value)
    }

    private fun fillFromService(value: AutofillValue) {
        super.autofill(value)
        automatic = true
    }
}

internal class Unlock(context: Context, private val setup: Boolean, private val open: (SecretString) -> Unit) :
    ScrollView(context) {

    private fun field(id: Int, hint: String) = PasswordInput(context).apply {
        styleField("", hint)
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
    private val button = context.button(if (setup) "Create notebook" else "Unlock", ::submit)
    private var submitted: SecretString? = null
    val creating get() = setup && !button.isEnabled

    init {
        isFillViewport = true
        password.partner = confirm
        confirm?.partner = password
        val form = context.column().apply {
            gravity = Gravity.CENTER_VERTICAL
            pad(24, 24)
            addView(context.label(if (setup) "Protect your notes" else "Unlock Dense Notes", 24, bold = true))
            if (setup) {
                addView(context.label("Choose a password of at least 12 characters to encrypt your notes. " +
                    "Use the same password on every device you sync.", 16).apply { pad(0, 12) })
                addView(context.label("Save the password in a password manager. Dense Notes cannot recover it.",
                    14, neutral).apply { pad(0, 6) })
                password.imeOptions = EditorInfo.IME_FLAG_NO_PERSONALIZED_LEARNING or EditorInfo.IME_ACTION_NEXT
                password.nextFocusForwardId = R.id.confirm_password
            }
            addView(context.label("This device opens your notes automatically when secure storage is available. " +
                "Use a screen lock to protect access.", 14, neutral).apply { pad(0, 6) })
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
        val input = password.text
        if (input.isBlank() || (setup && Character.codePointCount(input, 0, input.length) < 12)) {
            showError(if (setup) "Use at least 12 characters." else "Enter your notes password.")
            return
        }
        if (confirm != null && !matches(input, confirm.text)) {
            status.setText(R.string.password_mismatch)
            confirm.requestFocus()
            confirm.selectAll()
            return
        }
        val secret = try {
            SecretString.encode(input)
        } catch (_: CharacterCodingException) {
            showError("Enter a password with valid Unicode characters.")
            return
        }
        submitted = secret
        setBusy(true)
        status.setTextColor(neutral)
        status.text = if (setup) "Creating notebook…" else "Unlocking…"
        try {
            open(secret)
        } catch (failure: Throwable) {
            clearSecrets()
            throw failure
        }
    }

    private fun matches(a: CharSequence, b: CharSequence): Boolean {
        if (a.length != b.length) return false
        var difference = 0
        for (i in a.indices) difference = difference or (a[i].code xor b[i].code)
        return difference == 0
    }

    private fun setBusy(busy: Boolean) {
        password.isEnabled = !busy
        confirm?.isEnabled = !busy
        button.isEnabled = !busy
    }

    fun commitAutofill() {
        // Disabled EditTexts can omit their autofill value. Commit before detaching the form.
        setBusy(false)
        try {
            context.getSystemService(AutofillManager::class.java)?.commit()
        } finally {
            clearSecrets()
        }
    }

    fun clearSecrets(discardPending: Boolean = true) {
        if (discardPending) submitted?.close()
        submitted = null
        for (field in listOfNotNull(password, confirm)) {
            val text = field.text
            if (text.isNotEmpty()) {
                // clear() alone can leave the old contents in a gap buffer.
                text.replace(0, text.length, CharBuffer.allocate(text.length))
                text.clear()
            }
        }
    }

    fun showError(message: String) {
        setBusy(false)
        status.setTextColor(danger)
        status.text = message
        password.requestFocus()
        password.selectAll()
    }
}
