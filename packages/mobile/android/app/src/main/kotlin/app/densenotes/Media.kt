package app.densenotes

import android.annotation.SuppressLint
import android.app.AlertDialog
import android.content.ContentResolver
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.ImageDecoder
import android.net.Uri
import android.view.GestureDetector
import android.view.Gravity
import android.view.MotionEvent
import android.view.ScaleGestureDetector
import android.view.View
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.SeekBar
import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer
import java.util.concurrent.Executors
import kotlin.math.max
import kotlin.math.sqrt

internal const val IMAGE = 4
private const val MAX_BYTES = 20 * 1024 * 1024

// Only content explicitly offered by a picker or a drop. Never fetch a link.
internal fun ContentResolver.readImage(uri: Uri): ByteArray {
    require(uri.scheme == ContentResolver.SCHEME_CONTENT) { "Choose an image file." }
    val output = ByteArrayOutputStream()
    val buffer = ByteArray(32 * 1024)
    val stream = openInputStream(uri) ?: error("Cannot open this image.")
    stream.use {
        while (true) {
            val count = it.read(buffer)
            if (count < 0) break
            require(output.size() + count <= MAX_BYTES) { "Choose an image no larger than 20 MiB." }
            output.write(buffer, 0, count)
        }
    }
    return output.toByteArray()
}

// Decode one at a time. Size previews to fit a shared pixel budget per note.
private val decoder = Executors.newSingleThreadExecutor()

internal fun decodePicture(data: ByteArray, pixels: Int): Bitmap =
    ImageDecoder.decodeBitmap(ImageDecoder.createSource(ByteBuffer.wrap(data))) { decoder, info, _ ->
        val size = info.size
        val ratio = maxOf(1.0, max(size.width, size.height) / 4096.0,
            sqrt(size.width.toDouble() * size.height / pixels))
        decoder.setTargetSize(max(1, (size.width / ratio).toInt()), max(1, (size.height / ratio).toInt()))
    }

private fun ImageView.load(
    pixels: Int, data: () -> ByteArray, loaded: () -> Unit = {}, failed: () -> Unit
) {
    // A source change can detach this view while it is awaiting a decode.
    addOnAttachStateChangeListener(object : View.OnAttachStateChangeListener {
        private var task: java.util.concurrent.Future<*>? = null
        override fun onViewAttachedToWindow(v: View) {
            task = decoder.submit {
                val bitmap = runCatching { decodePicture(data(), pixels) }.getOrNull()
                post {
                    if (isAttachedToWindow) {
                        if (bitmap == null) failed() else {
                            setImageBitmap(bitmap)
                            loaded()
                        }
                    }
                }
            }
        }
        override fun onViewDetachedFromWindow(v: View) {
            task?.cancel(false)
        }
    })
}

internal fun Context.mediaBlock(
    description: String, width: Int, pixels: Int, data: () -> ByteArray,
    fallback: String? = null, edit: (() -> Unit)? = null, open: () -> Unit
): View {
    val preview = ImageView(this).apply {
        adjustViewBounds = true
        scaleType = ImageView.ScaleType.FIT_CENTER
        minimumHeight = dp(48)
    }
    return row().apply {
        contentDescription = description
        weightSum = 100f
        setOnClickListener { open() }
        preview.load(pixels, data) {
            removeView(preview)
            contentDescription = null
            val message = if (fallback == null) "Image unavailable · tap for options"
                else "Mermaid preview unavailable · tap to edit\n$fallback"
            addView(label(message, 15, neutral).apply { pad(8, 12) })
            if (edit != null) setOnClickListener { edit() }
        }
        addView(preview, LinearLayout.LayoutParams(0, -2, width.toFloat()))
        layoutParams = LinearLayout.LayoutParams(-1, -2).apply { bottomMargin = dp(14) }
    }
}

@SuppressLint("ClickableViewAccessibility")
internal fun Context.zoomViewer(description: String, load: () -> ByteArray): FrameLayout {
    val frame = FrameLayout(this).apply { setBackgroundColor(Color.WHITE); minimumHeight = dp(160) }
    val image = ImageView(this).apply {
        contentDescription = description
        scaleType = ImageView.ScaleType.FIT_CENTER
    }
    frame.addView(image)
    val loading = label("Loading…", 15, neutral).apply { gravity = Gravity.CENTER }
    frame.addView(loading)
    image.load(6_000_000, load, loaded = { loading.visibility = View.GONE }) {
        loading.setText(R.string.preview_unavailable)
    }

    fun transform(scale: Float, x: Float, y: Float) {
        val bitmap = image.drawable ?: return
        val fit = minOf(frame.width.toFloat() / bitmap.intrinsicWidth, frame.height.toFloat() / bitmap.intrinsicHeight)
        val dx = max(0f, bitmap.intrinsicWidth * fit * scale - frame.width) / 2
        val dy = max(0f, bitmap.intrinsicHeight * fit * scale - frame.height) / 2
        image.scaleX = scale
        image.scaleY = scale
        image.translationX = x.coerceIn(-dx, dx)
        image.translationY = y.coerceIn(-dy, dy)
    }
    val pinch = ScaleGestureDetector(this, object : ScaleGestureDetector.SimpleOnScaleGestureListener() {
        override fun onScale(detector: ScaleGestureDetector): Boolean {
            val scale = (image.scaleX * detector.scaleFactor).coerceIn(1f, 8f)
            val change = scale / image.scaleX - 1
            transform(scale, image.translationX + change * (frame.width / 2f - detector.focusX + image.translationX),
                image.translationY + change * (frame.height / 2f - detector.focusY + image.translationY))
            return true
        }
    })
    var x = 0f
    var y = 0f
    frame.setOnClickListener {
        if (image.scaleX > 1f) transform(1f, 0f, 0f)
        else transform(2f, frame.width / 2f - x, frame.height / 2f - y)
    }
    val move = GestureDetector(this, object : GestureDetector.SimpleOnGestureListener() {
        override fun onDown(e: MotionEvent) = true

        override fun onSingleTapUp(e: MotionEvent): Boolean {
            x = e.x
            y = e.y
            return frame.performClick()
        }

        override fun onScroll(start: MotionEvent?, current: MotionEvent, dx: Float, dy: Float): Boolean {
            if (!pinch.isInProgress) transform(image.scaleX, image.translationX - dx, image.translationY - dy)
            return true
        }
    })
    frame.setOnTouchListener { _, event ->
        pinch.onTouchEvent(event)
        move.onTouchEvent(event)
        true
    }
    return frame
}

internal fun Context.mediaDialog(
    description: String, width: Int, data: () -> ByteArray,
    edit: (() -> Unit)? = null, resize: ((Int) -> Unit)? = null, remove: (() -> Unit)? = null
): AlertDialog {
    val content = column()
    content.fill(zoomViewer(description, data))
    val dialog = AlertDialog.Builder(this).setView(content).setNegativeButton("Close", null)
    if (edit != null) dialog.setPositiveButton("Edit source") { _, _ -> edit() }
    if (resize != null) {
        val size = label(getString(R.string.note_width, width), 15)
        val slider = SeekBar(this).apply {
            contentDescription = "Width relative to note"
            min = 1
            max = 100
            progress = width
            setOnSeekBarChangeListener(object : SeekBar.OnSeekBarChangeListener {
                override fun onProgressChanged(view: SeekBar, value: Int, user: Boolean) {
                    size.text = getString(R.string.note_width, value)
                }
                override fun onStartTrackingTouch(view: SeekBar) {}
                override fun onStopTrackingTouch(view: SeekBar) {}
            })
        }
        content.addView(row().apply { pad(16, 8); addView(size); fill(slider) })
        dialog.setPositiveButton("Resize") { _, _ -> resize(slider.progress) }
    }
    if (remove != null) dialog.setNeutralButton("Remove") { _, _ -> remove() }
    return dialog.privateDialog().apply {
        show()
        window?.setLayout(-1, -1)
    }
}
