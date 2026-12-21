package app.densenotes

import android.accounts.Account
import android.accounts.AccountManager
import android.content.Intent
import android.os.Bundle
import mobile.Mobile
import java.io.IOException

// Fake the Android OAuth replies and Drive requests, without a Google
// account, Play services, network traffic or a real access token.
internal fun driveBackupChecks() {
    // Exercise the actual JNI boundary with a path that can never upload.
    val input = "test token".toByteArray()
    val refused = runCatching { Mobile.uploadDrive("plaintext.zip", input) }.exceptionOrNull()
    check(refused?.message == "invalid backup file" && input.all { it == 0.toByte() })

    val account = Account("person@example.com", "com.google")
    val other = Account("other@example.com", "com.google")
    val target = driveTarget(account.name)
    check(target == "android-drive:542d240129883c019e106e3b1b2d3f3cb3537c43c425364de8e951d5a3083345")
    check(driveAccount(arrayOf(other, account), target) == account)
    check(driveAccount(arrayOf(other), target) == null)
    check(driveAccount(arrayOf(Account(account.name, "other")), target) == null)
    check(driveAccount(arrayOf(account), target.dropLast(1)) == null)

    fun token(value: String, owner: Account = account) = Bundle().apply {
        putString(AccountManager.KEY_ACCOUNT_TYPE, owner.type)
        putString(AccountManager.KEY_ACCOUNT_NAME, owner.name)
        putString(AccountManager.KEY_AUTHTOKEN, value)
    }

    val replies = listOf(token("expired"), token("new"))
    val issued = mutableListOf<ByteArray>()
    val invalidated = mutableListOf<String>()
    uploadWithGoogleAccount(account, { replies[issued.size] }, { invalidated.add(it) }) {
        issued.add(it)
        if (it.contentEquals("expired".toByteArray())) throw IOException("Google Drive authorization expired")
        check(it.contentEquals("new".toByteArray()))
    }
    check(issued.size == 2 && invalidated == listOf("expired"))
    check(issued.all { bytes -> bytes.all { it == 0.toByte() } })
    check(replies.none { it.containsKey(AccountManager.KEY_AUTHTOKEN) })

    // Never start an interactive sign-in or upload to another account on
    // the backup worker. Authenticator errors may contain private details.
    val prompt = token("ignored").apply { putParcelable(AccountManager.KEY_INTENT, Intent()) }
    var calls = 0
    fun rejected(authorize: () -> Bundle) {
        val failure = runCatching {
            uploadWithGoogleAccount(account, authorize, { calls++ }) { calls++ }
        }.exceptionOrNull()
        check(failure is IOException && "private" !in failure.toString() && failure.cause == null)
        check(calls == 0)
    }
    rejected { prompt }
    check(!prompt.containsKey(AccountManager.KEY_AUTHTOKEN))
    rejected { token("private", other) }
    rejected { token("") }
    rejected { throw IOException("private") }

    fun failUpload(message: String, expectedCalls: Int) {
        invalidated.clear()
        issued.clear()
        val failure = runCatching {
            uploadWithGoogleAccount(account, { token("fake") }, { invalidated.add(it) }) {
                issued.add(it)
                throw IOException(message)
            }
        }.exceptionOrNull()
        check(failure is IOException && issued.size == expectedCalls)
        check(invalidated.size == expectedCalls - 1)
        check(issued.all { bytes -> bytes.all { it == 0.toByte() } })
    }
    failUpload("Google Drive authorization expired", 2)
    failUpload("Google Drive denied access", 1)
}
