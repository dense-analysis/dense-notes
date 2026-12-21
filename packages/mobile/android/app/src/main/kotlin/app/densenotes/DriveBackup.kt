package app.densenotes

import android.accounts.Account
import android.accounts.AccountManager
import android.annotation.SuppressLint
import android.app.Activity
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.os.Bundle
import mobile.Mobile
import mobile.Uploader
import java.io.IOException
import java.security.MessageDigest
import java.util.concurrent.TimeUnit

internal const val GOOGLE_ACCOUNT = 6
internal const val DRIVE_TARGET = "android-drive:"
private const val GOOGLE = "com.google"
private const val PLAY_SERVICES = "com.google.android.gms"
private const val DRIVE_TOKEN = "oauth2:https://www.googleapis.com/auth/drive.file"
private const val RECONNECT = "Reconnect Google Drive in Settings"

// On devices without Google Play services an unrelated app could register
// the same account type and supply a token for its own Drive. Check the
// signing lineage against https://www.google.com/.well-known/assetlinks.json.
private val playServicesSigners = arrayOf(
    "f0fd6c5b410f25cb25c3b53346c8972fae30f8ee7411df910480ad6b2d60db83",
    "1975b2f17177bc89a5dff31f9e64a6cae281a53dc1d1d59b1d147fe1c82afa00",
    "7ce83c1b71f3d572fed04c8d40c5cb10ff75e6d87d9df6fbd53f0468c2905053",
    "d22cc500299fb22873a01a010de1c82fbe4d061119b94814dd301dab50cb7678",
    "5f2391277b1dbd489000467e4c2fa6af802430080457dce2f618992e9dfb5402",
    "8fd4a0e7b8eb7c726d2dac79445b2c7931f62b7eb692f5044bdcfdfaad070a36",
)

internal fun Context.googleAccounts(): AccountManager? = runCatching {
    AccountManager.get(this).takeIf { manager ->
        manager.authenticatorTypes.any { it.type == GOOGLE && it.packageName == PLAY_SERVICES } &&
            playServicesSigners.any {
                packageManager.hasSigningCertificate(PLAY_SERVICES, it.hexToByteArray(), PackageManager.CERT_INPUT_SHA256)
            }
    }
}.getOrNull()

// Only the account selector goes into local settings. Android owns the
// credentials. Never substitute another visible account after sign-out.
internal fun driveTarget(name: String) =
    DRIVE_TARGET + MessageDigest.getInstance("SHA-256").digest(name.toByteArray()).toHexString()

internal fun driveAccount(accounts: Array<Account>, target: String) =
    accounts.singleOrNull { it.type == GOOGLE && driveTarget(it.name) == target }

// Since API 26 the system chooser grants visibility to the selected account.
@SuppressLint("MissingPermission")
internal fun AccountManager.driveAccount(target: String): Account? =
    runCatching { driveAccount(getAccountsByType(GOOGLE), target) }.getOrNull()

internal fun googleAccountPicker(): Intent = AccountManager.newChooseAccountIntent(
    null, null, arrayOf(GOOGLE), "Choose a Google account for encrypted backups", null, null, null
)

private fun Bundle.tokenFor(account: Account): String {
    if (containsKey(AccountManager.KEY_INTENT) ||
        getString(AccountManager.KEY_ACCOUNT_TYPE) != account.type ||
        getString(AccountManager.KEY_ACCOUNT_NAME) != account.name) throw IOException(RECONNECT)
    return getString(AccountManager.KEY_AUTHTOKEN)?.takeIf { it.isNotBlank() } ?: throw IOException(RECONNECT)
}

// Only a deliberate action in Settings can launch Google's consent UI.
internal fun Activity.authorizeDrive(data: Intent, done: (Result<String>) -> Unit) {
    try {
        val manager = checkNotNull(googleAccounts())
        check(data.getStringExtra(AccountManager.KEY_ACCOUNT_TYPE) == GOOGLE)
        val target = driveTarget(checkNotNull(data.getStringExtra(AccountManager.KEY_ACCOUNT_NAME)))
        val account = checkNotNull(manager.driveAccount(target))
        manager.getAuthToken(account, DRIVE_TOKEN, null, this, { future ->
            done(runCatching {
                val reply = future.result
                try {
                    reply.tokenFor(account)
                    target
                } finally {
                    reply.remove(AccountManager.KEY_AUTHTOKEN)
                }
            })
        }, null)
    } catch (e: Exception) {
        done(Result.failure(e))
    }
}

// AccountManager necessarily returns an immutable String. Release it from
// the Bundle and wipe the mutable JNI input on every exit. Only Go's fixed
// Drive errors can reach the status panel, never authenticator diagnostics.
internal fun uploadWithGoogleAccount(
    account: Account, authorize: () -> Bundle, invalidate: (String) -> Unit, upload: (ByteArray) -> Unit
) {
    repeat(2) { attempt ->
        val reply = try {
            authorize()
        } catch (_: Exception) {
            throw IOException("Cannot sign in to Google Drive. Check your connection or reconnect in Settings")
        }
        try {
            val token = reply.tokenFor(account)
            try {
                SecretString(token.toByteArray()).consume(upload)
                return
            } catch (e: Exception) {
                if (e.message != "Google Drive authorization expired") throw e
                if (attempt != 0 || runCatching { invalidate(token) }.isFailure) throw IOException(RECONNECT)
            }
        } finally {
            reply.remove(AccountManager.KEY_AUTHTOKEN)
        }
    }
}

// Called on Go's backup worker. Never open a chooser, raise a notification
// or silently redirect an existing backup to a new destination.
internal fun deviceBackup(context: Context): Uploader {
    val document = documentBackup(context.contentResolver)
    return Uploader { target, path ->
        if (target.startsWith(DRIVE_TARGET)) {
            val manager = context.googleAccounts() ?: throw IOException(RECONNECT)
            val account = manager.driveAccount(target) ?: throw IOException(RECONNECT)
            uploadWithGoogleAccount(account, {
                manager.getAuthToken(account, DRIVE_TOKEN, null, false, null, null)
                    .getResult(30, TimeUnit.SECONDS)
            }, { manager.invalidateAuthToken(GOOGLE, it) }) { Mobile.uploadDrive(path, it) }
        } else {
            document.upload(target, path)
        }
    }
}
