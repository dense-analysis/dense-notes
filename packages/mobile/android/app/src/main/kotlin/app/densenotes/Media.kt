package app.densenotes

import android.annotation.SuppressLint
import android.app.AlertDialog
import android.app.Dialog
import android.content.ContentResolver
import android.content.Context
import android.content.res.ColorStateList
import android.content.res.Configuration
import android.graphics.Bitmap
import android.graphics.Color
import android.graphics.ImageDecoder
import android.graphics.Rect
import android.graphics.drawable.ColorDrawable
import android.graphics.drawable.RippleDrawable
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.view.DragAndDropPermissions
import android.view.GestureDetector
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.ScaleGestureDetector
import android.view.View
import android.view.WindowInsets
import android.view.WindowManager
import android.widget.Button
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import mobile.Client
import org.json.JSONArray
import java.io.ByteArrayOutputStream
import java.nio.ByteBuffer
import java.util.concurrent.Executors
import kotlin.concurrent.thread
import kotlin.math.max
import kotlin.math.pow
import kotlin.math.sqrt

internal const val IMAGE = 4
private const val MAX_BYTES = 20 * 1024 * 1024

// Only content explicitly offered by a picker, drop or share. Never fetch a link.
internal fun ContentResolver.readImage(uri: Uri): ByteArray {
    require(uri.scheme == ContentResolver.SCHEME_CONTENT) { "Choose an image file." }
    val output = ByteArrayOutputStream()
    val buffer = ByteArray(32 * 1024)
    val stream = openInputStream(uri) ?: error("Cannot open this image.")
    stream.use {
        while (true) {
            val count = it.read(buffer)
            if (count < 0) break
            if (Thread.currentThread().isInterrupted) throw InterruptedException()
            require(output.size() + count <= MAX_BYTES) { "Choose an image no larger than 20 MiB." }
            output.write(buffer, 0, count)
        }
    }
    return output.toByteArray()
}

// Keep at most one source image in memory. Insert the links as a single
// editor change only after every file passed the core's validation.
internal fun Context.importImages(
    client: Client, uris: List<Uri>, permissions: DragAndDropPermissions? = null,
    complete: (Result<List<String>>) -> Unit
): Thread {
    val resolver = applicationContext.contentResolver
    val handler = Handler(mainLooper)
    return thread(name = "Import note images") {
        val result = runCatching {
            uris.map {
                if (Thread.currentThread().isInterrupted) throw InterruptedException()
                client.addImage(resolver.readImage(it))
            }
        }
        permissions?.release()
        handler.post { complete(result) }
    }
}

// Decode one at a time. Size previews to fit a shared pixel budget per note.
private val decoder = Executors.newSingleThreadExecutor()

internal fun JSONArray.previewPixels(): Int {
    val pictures = (0 until length()).count {
        val kind = getJSONObject(it).getString("Kind")
        kind == "image" || kind == "mermaid"
    }
    return (8_000_000 / pictures.coerceAtLeast(1)).coerceIn(1, 1_048_576)
}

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
    cache: MediaPreview? = null, reveal: Boolean = false, open: (Float) -> Unit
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
        // Earlier pictures can push this one off screen as they decode.
        // Reveal the shared picture once it has its own measured height.
        var revealOnce = reveal
        preview.load(pixels, data, cache, loaded = {
            if (revealOnce) {
                revealOnce = false
                post { requestRectangleOnScreen(Rect(0, 0, this.width, height), true) }
            }
        }) {
            removeView(preview)
            contentDescription = null
            val message = when {
                fallback == null && begin == null -> "Image unavailable"
                fallback == null -> "Image unavailable · tap for options"
                edit == null -> "Mermaid preview unavailable\n$fallback"
                else -> "Mermaid preview unavailable · tap to edit\n$fallback"
            }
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

private val Context.night: Boolean
    get() = resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK == Configuration.UI_MODE_NIGHT_YES

@SuppressLint("ClickableViewAccessibility")
internal fun Context.zoomViewer(
    description: String, initialZoom: Float = 1f, toggleControls: (() -> Unit)? = null, load: () -> ByteArray
): FrameLayout {
    val dark = toggleControls != null && night
    val frame = FrameLayout(this).apply {
        setBackgroundColor(if (dark) Color.BLACK else Color.WHITE)
        minimumHeight = dp(160)
    }
    val image = ImageView(this).apply {
        contentDescription = description
        scaleType = ImageView.ScaleType.FIT_CENTER
        scaleX = initialZoom
        scaleY = initialZoom
    }
    frame.addView(image, -1, -1)
    val loading = label("Loading…", 15, if (dark) Color.WHITE else neutral).apply { gravity = Gravity.CENTER }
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

// System Back dismisses the topmost window. Keep the image and its overlay
// inside the system bars so navigation stays visible even when zoomed.
internal class PictureViewer(
    host: Context, description: String, zoom: Float, data: () -> ByteArray, private val remove: () -> Unit
) : Dialog(host, if (host.night) android.R.style.Theme_Material_NoActionBar else R.style.AppTheme) {
    private val panel = if (host.night) Color.rgb(42, 42, 46) else Color.rgb(249, 249, 251)
    private val inkColor = if (host.night) Color.WHITE else ink
    var confirmation: Dialog? = null
        private set

    init {
        val window = requireNotNull(this.window)
        window.inheritCapturePolicy()
        window.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_HIDDEN)
        val root = FrameLayout(context).apply {
            setBackgroundColor(if (context.night) Color.BLACK else Color.WHITE)
        }
        if (Build.VERSION.SDK_INT >= 30) {
            if (Build.VERSION.SDK_INT < 35) {
                @Suppress("DEPRECATION")
                window.setDecorFitsSystemWindows(false)
            }
            root.setOnApplyWindowInsetsListener { view, insets ->
                val bounds = insets.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout())
                view.setPadding(bounds.left, bounds.top, bounds.right, bounds.bottom)
                WindowInsets.CONSUMED
            }
        }
        val bin = context.icon(R.drawable.ic_trash, "Remove image", ::confirmRemoval).apply {
            setColorFilter(inkColor)
            background = RippleDrawable(ColorStateList.valueOf(0x30808080), context.rounded(panel, 28), null)
            elevation = context.dp(3).toFloat()
        }
        val viewer = context.zoomViewer(description, zoom, {
            bin.visibility = if (bin.visibility == View.VISIBLE) View.INVISIBLE else View.VISIBLE
        }, data)
        // The toolbar overlays the image. Toggling it never changes the fit or zoom.
        root.addView(viewer, -1, -1)
        root.addView(bin, FrameLayout.LayoutParams(context.dp(88), context.dp(56),
            Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL).apply { bottomMargin = context.dp(12) })
        setOnKeyListener { _, _, event -> event.deleteImage(::confirmRemoval) }
        setContentView(root)
        window.setLayout(-1, -1)
    }

    private fun confirmRemoval() {
        if (!isShowing || confirmation?.isShowing == true) return
        val dialog = Dialog(context, android.R.style.Theme_Material_Dialog_NoActionBar)
        val question = "Remove this image from the note?"
        dialog.setTitle(question)
        dialog.setCanceledOnTouchOutside(true)
        requireNotNull(dialog.window).apply {
            inheritCapturePolicy()
            setBackgroundDrawable(ColorDrawable(Color.TRANSPARENT))
            setDimAmount(.22f)
            setGravity(Gravity.BOTTOM)
        }
        fun action(title: String, run: () -> Unit) = Button(context, null, android.R.attr.borderlessButtonStyle).apply {
            text = title
            textSize = 17f
            isAllCaps = false
            setTextColor(inkColor)
            minHeight = context.dp(48)
            pad(4, 4)
            setOnClickListener { run() }
        }
        val card = context.column().apply {
            background = context.rounded(panel, 26)
            pad(12, 8)
            addView(context.label(question, 16, inkColor).apply { pad(12, 12) })
            addView(context.row().apply {
                addView(action("Cancel", dialog::cancel), LinearLayout.LayoutParams(0, -2, 2f))
                addView(View(context).apply { setBackgroundColor(if (context.night) neutral else edge) },
                    context.dp(1), context.dp(18))
                addView(action("Remove from note") {
                    if (dialog.isShowing && isShowing) {
                        dismiss()
                        remove()
                    }
                }, LinearLayout.LayoutParams(0, -2, 3f))
            })
        }
        dialog.setContentView(ScrollView(context).apply {
            minimumWidth = context.dp(420)
            pad(10, 8)
            addView(card, -1, -2)
        })
        confirmation = dialog
        dialog.show()
    }

    override fun onStop() {
        confirmation?.dismiss()
        confirmation = null
        super.onStop()
    }
}

internal fun Context.mediaDialog(
    description: String, zoom: Float, data: () -> ByteArray,
    edit: (() -> Unit)? = null, remove: (() -> Unit)? = null
): Dialog {
    if (remove != null) return PictureViewer(this, description, zoom, data, remove).apply { show() }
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
