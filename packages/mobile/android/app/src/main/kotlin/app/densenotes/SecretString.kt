package app.densenotes

import android.text.Editable
import java.io.Closeable
import java.nio.ByteBuffer
import java.nio.CharBuffer

// Takes ownership of a mutable JNI input. Cancellation can discard a queued
// password without waiting for a running unlock on the worker thread.
internal class SecretString(input: ByteArray) : Closeable {
    @Transient private var bytes: ByteArray? = input

    override fun toString() = "[REDACTED]"

    fun <T> consume(block: (ByteArray) -> T): T {
        val data = synchronized(this) { checkNotNull(bytes).also { bytes = null } }
        return try {
            block(data)
        } finally {
            data.fill(0)
        }
    }

    @Synchronized override fun close() {
        bytes?.fill(0)
        bytes = null
    }

    companion object {
        // Never call toString on the EditText. Give the encoder writable
        // backing arrays so it does not need its own character scratch copy.
        fun encode(input: Editable): SecretString {
            val chars = CharArray(input.length)
            val encoder = Charsets.UTF_8.newEncoder()
            val output = ByteBuffer.allocate(Math.multiplyExact(chars.size, encoder.maxBytesPerChar().toInt()))
            try {
                input.getChars(0, chars.size, chars, 0)
                val result = encoder.encode(CharBuffer.wrap(chars), output, true)
                if (!result.isUnderflow) result.throwException()
                val end = encoder.flush(output)
                if (!end.isUnderflow) end.throwException()
                return SecretString(output.array().copyOf(output.position()))
            } finally {
                chars.fill('\u0000')
                output.array().fill(0)
            }
        }
    }
}
