package app.densenotes

import android.content.Context
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.AtomicFile
import mobile.Client
import mobile.Mobile
import mobile.Uploader
import java.io.File
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

private const val STORE = "AndroidKeyStore"
private const val CIPHER = "AES/GCM/NoPadding"
private const val IV_BYTES = 12
private const val KEY_BYTES = 32
private const val TAG_BITS = 128

// One installation has one notebook. The Keystore key stays on this device.
// The wrapped device secret is separate from Go's encrypted unlock record.
// Call from the same serial worker that opens and upgrades the notebook.
internal class DeviceUnlock(context: Context, private val alias: String = "dense-notes-unlock-v1") {
    private val record by lazy { AtomicFile(File(context.noBackupFilesDir, alias)) }
    private fun store() = KeyStore.getInstance(STORE).apply { load(null) }

    private fun identity(dir: String): ByteArray {
        val id = Mobile.deviceID(dir)
        require(id.isNotEmpty())
        return id.toByteArray(Charsets.UTF_8)
    }

    private fun read() = record.openRead().use {
        require(it.channel.size() == (IV_BYTES + KEY_BYTES + TAG_BITS / 8).toLong())
        it.readBytes()
    }

    // Any missing, stale, or unreadable saved key falls back to the password.
    fun openIfSaved(dir: String, uploader: Uploader): Client? = runCatching {
        val data = read()
        val key = store().getKey(alias, null) as? SecretKey ?: return null
        val cipher = Cipher.getInstance(CIPHER)
        cipher.init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(TAG_BITS, data, 0, IV_BYTES))
        cipher.updateAAD(identity(dir))
        val secret = cipher.doFinal(data, IV_BYTES, data.size - IV_BYTES)
        try {
            Mobile.openRemembered(dir, secret, uploader)
        } finally {
            secret.fill(0)
        }
    }.getOrNull()

    // A successful password unlock replaces even an unusable old Keystore key.
    fun remember(dir: String, client: Client): Boolean = try {
        save(dir, client)
        true
    } catch (_: Exception) {
        // Drop the incomplete pair, leaving the password-unlocked session open.
        runCatching { forget(client) }
        false
    }

    private fun save(dir: String, client: Client) {
        val id = identity(dir)
        val generator = KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, STORE)
        generator.init(KeyGenParameterSpec.Builder(alias, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
            .setKeySize(256)
            .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
            .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
            .setUserAuthenticationRequired(false)
            .build())
        val cipher = Cipher.getInstance(CIPHER)
        cipher.init(Cipher.ENCRYPT_MODE, generator.generateKey())
        cipher.updateAAD(id)
        val iv = cipher.iv
        val secret = client.deviceKey()
        val wrapped = try {
            require(secret.size == KEY_BYTES && iv.size == IV_BYTES)
            cipher.doFinal(secret)
        } finally {
            secret.fill(0)
        }
        val stream = record.startWrite()
        try {
            stream.write(iv)
            stream.write(wrapped)
            record.finishWrite(stream)
        } catch (failure: Exception) {
            record.failWrite(stream)
            throw failure
        }
        // AtomicFile can log a failed rename without throwing an exception.
        check(read().contentEquals(iv + wrapped))
    }

    fun forget(client: Client) {
        try {
            client.forgetDevice()
        } finally {
            clearKeystore()
        }
    }

    private fun clearKeystore() {
        try {
            val ks = store()
            if (ks.containsAlias(alias)) ks.deleteEntry(alias)
            check(!ks.containsAlias(alias))
        } finally {
            record.delete()
            check(!record.baseFile.exists())
        }
    }
}
