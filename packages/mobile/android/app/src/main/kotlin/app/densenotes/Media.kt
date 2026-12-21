package app.densenotes

import android.annotation.SuppressLint
import android.app.AlertDialog
import android.app.Dialog
import android.content.ContentResolver
import android.content.Context
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.ImageDecoder
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.view.GestureDetector
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.ScaleGestureDetector
import android.view.View
import android.view.WindowInsets
import android.view.WindowInsetsController
import android.view.WindowManager
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer
import java.util.concurrent.Executors
import kotlin.concurrent.thread
import kotlin.math.max
import kotlin.math.pow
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

// Shared by identical previews in one open note only. An in-flight decode
// can finish after its old row detaches and still serve the replacement row.
internal class MediaPreview {
    @Volatile var bitmap: Bitmap? = null
}

private fun ImageView.load(
    pixels: Int, data: () -> ByteArray, cache: MediaPreview? = null, loaded: () -> Unit = {}, failed: () -> Unit
) {
    cache?.bitmap?.let {
        setImageBitmap(it)
        return
    }
    // A source change can detach this view while it is awaiting a decode.
    addOnAttachStateChangeListener(object : View.OnAttachStateChangeListener {
        private var task: java.util.concurrent.Future<*>? = null
        override fun onViewAttachedToWindow(v: View) {
            task = decoder.submit {
                val bitmap = runCatching {
                    cache?.bitmap ?: decodePicture(data(), pixels).also { cache?.bitmap = it }
                }.getOrNull()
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
    fallback: String? = null, edit: (() -> Unit)? = null, begin: (() -> ImageEdits)? = null,
    cache: MediaPreview? = null, open: (Float) -> Unit
): View {
    val preview = if (begin == null) ImageView(this) else ImagePreview(this, width, begin)
    preview.apply {
        adjustViewBounds = true
        scaleType = ImageView.ScaleType.FIT_CENTER
        minimumHeight = dp(48)
    }
    return row().apply {
        contentDescription = description
        weightSum = 100f
        gravity = Gravity.CENTER
        setOnClickListener { open(1f) }
        if (begin != null) imageActions(width, begin)
        setOnGenericMotionListener { _, event ->
            event.controlZoom { open(it.coerceIn(1f, 8f)) }
        }
        preview.load(pixels, data, cache) {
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

private fun MotionEvent.controlZoom(zoom: (Float) -> Unit): Boolean {
    if (action != MotionEvent.ACTION_SCROLL || metaState and KeyEvent.META_CTRL_ON == 0) return false
    val delta = getAxisValue(MotionEvent.AXIS_VSCROLL)
    if (delta == 0f) return false
    zoom(1.25f.pow(delta))
    return true
}

@SuppressLint("ClickableViewAccessibility")
internal fun Context.zoomViewer(
    description: String, initialZoom: Float = 1f, toggleControls: (() -> Unit)? = null, load: () -> ByteArray
): FrameLayout {
    val picture = toggleControls != null
    val frame = FrameLayout(this).apply {
        setBackgroundColor(if (picture) Color.BLACK else Color.WHITE)
        minimumHeight = dp(160)
    }
    val image = ImageView(this).apply {
        contentDescription = description
        scaleType = ImageView.ScaleType.FIT_CENTER
        scaleX = initialZoom
        scaleY = initialZoom
    }
    frame.addView(image, -1, -1)
    val loading = label("Loading…", 15, if (picture) Color.WHITE else neutral).apply { gravity = Gravity.CENTER }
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
    frame.addOnLayoutChangeListener { _, _, _, _, _, _, _, _, _ ->
        transform(image.scaleX, image.translationX, image.translationY)
    }
    fun zoomAt(factor: Float, x: Float, y: Float) {
        val scale = (image.scaleX * factor).coerceIn(1f, 8f)
        val change = scale / image.scaleX - 1
        transform(scale, image.translationX + change * (frame.width / 2f - x + image.translationX),
            image.translationY + change * (frame.height / 2f - y + image.translationY))
    }
    frame.setOnGenericMotionListener { _, event ->
        event.controlZoom { zoomAt(it, event.x, event.y) }
    }
    val pinch = ScaleGestureDetector(this, object : ScaleGestureDetector.SimpleOnScaleGestureListener() {
        override fun onScale(detector: ScaleGestureDetector): Boolean {
            zoomAt(detector.scaleFactor, detector.focusX, detector.focusY)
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

        override fun onSingleTapConfirmed(e: MotionEvent): Boolean {
            toggleControls?.invoke()
            return true
        }

        override fun onDoubleTap(e: MotionEvent): Boolean {
            if (toggleControls != null) {
                x = e.x
                y = e.y
                frame.performClick()
            }
            return true
        }

        override fun onSingleTapUp(e: MotionEvent): Boolean {
            if (toggleControls != null) return true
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

internal fun KeyEvent.deleteImage(remove: () -> Unit): Boolean {
    if (!hasNoModifiers() || keyCode != KeyEvent.KEYCODE_FORWARD_DEL && keyCode != KeyEvent.KEYCODE_DEL) return false
    if (action == KeyEvent.ACTION_UP && !isCanceled) remove()
    return true
}

// A non-floating window gives FIT_CENTER the entire viewport. Overlay
// controls must never participate in measuring the image (or its zoom).
private fun Context.pictureViewer(
    description: String, zoom: Float, data: () -> ByteArray, remove: () -> Unit
): Dialog {
    val dialog = Dialog(this, android.R.style.Theme_Material_NoActionBar_Fullscreen)
    val window = requireNotNull(dialog.window)
    window.addFlags(WindowManager.LayoutParams.FLAG_SECURE)
    val controls = row().apply { pad(12, 12) }
    val viewer = zoomViewer(description, zoom, {
        controls.visibility = if (controls.visibility == View.VISIBLE) View.INVISIBLE else View.VISIBLE
    }, data)
    fun action(resource: Int, title: String, run: () -> Unit) = icon(resource, title, run).apply {
        background = rounded(0xA6333333.toInt(), 24)
        setColorFilter(Color.WHITE)
    }
    fun delete() {
        dialog.dismiss()
        remove()
    }
    controls.addView(action(R.drawable.ic_close, "Close", dialog::dismiss))
    controls.fill(View(this))
    controls.addView(action(R.drawable.ic_trash, "Remove image", ::delete))
    viewer.addView(controls, FrameLayout.LayoutParams(-1, -2, Gravity.TOP))
    dialog.setOnKeyListener { _, _, event -> event.deleteImage(::delete) }
    dialog.setContentView(viewer)
    dialog.show()
    if (Build.VERSION.SDK_INT >= 30) {
        controls.setOnApplyWindowInsetsListener { view, insets ->
            val safe = insets.getInsets(WindowInsets.Type.displayCutout() or WindowInsets.Type.systemBars())
            val gap = dp(12)
            view.setPadding(gap + safe.left, gap + safe.top, gap + safe.right, gap)
            insets
        }
        window.insetsController?.apply {
            systemBarsBehavior = WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
            hide(WindowInsets.Type.systemBars())
        }
    } else {
        @Suppress("DEPRECATION")
        window.decorView.systemUiVisibility = View.SYSTEM_UI_FLAG_IMMERSIVE_STICKY or
            View.SYSTEM_UI_FLAG_FULLSCREEN or View.SYSTEM_UI_FLAG_HIDE_NAVIGATION
    }
    return dialog
}

internal fun Context.mediaDialog(
    description: String, zoom: Float, data: () -> ByteArray,
    edit: (() -> Unit)? = null, remove: (() -> Unit)? = null
): Dialog {
    if (remove != null) return pictureViewer(description, zoom, data, remove)
    val rendered by lazy(data)
    val dialog = AlertDialog.Builder(this).setView(zoomViewer(description, zoom) { rendered })
        .setNegativeButton("Close", null)
    if (edit != null) {
        dialog.setPositiveButton("Edit source") { _, _ -> edit() }
        dialog.setNeutralButton("Copy image") { _, _ ->
            thread(name = "Copy Mermaid diagram") {
                val png = runCatching { rendered }.getOrNull()
                Handler(mainLooper).post {
                    if (png == null) message("Couldn't copy this diagram.")
                    else copyToClipboard(DiagramClipboard.image(this, png))
                }
            }
        }
    }
    return dialog.privateDialog().apply {
        show()
        window?.setLayout(-1, -1)
    }
}
