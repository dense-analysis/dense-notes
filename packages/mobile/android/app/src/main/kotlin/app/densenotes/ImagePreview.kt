package app.densenotes

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.os.Bundle
import android.view.InputDevice
import android.view.MotionEvent
import android.view.View
import android.view.ViewConfiguration
import android.view.accessibility.AccessibilityNodeInfo
import android.widget.ImageView
import android.widget.LinearLayout
import kotlin.math.abs
import kotlin.math.ceil
import kotlin.math.roundToInt

// Capture the document and its offsets once at pointer down. A null position
// cancels a move. Only the release writes a change to the note.
internal class ImageEdits(val resize: (Int) -> Boolean, val move: (y: Float?, finish: Boolean) -> Unit)

// Created by mediaBlock with a note-bound edit callback. Never inflated from XML.
@SuppressLint("ViewConstructor")
internal class ImagePreview(context: Context, private val percent: Int, private val begin: () -> ImageEdits) :
    ImageView(context) {

    private val paint = Paint(Paint.ANTI_ALIAS_FLAG)
    private val slop = ViewConfiguration.get(context).scaledTouchSlop
    private var edits: ImageEdits? = null
    private var initialX = 0f
    private var initialY = 0f
    private var cornerX = 0
    private var cornerY = 0
    private var mouse = false
    private var resizing = false
    private var moving = false
    private var pending = percent
    private val hold = Runnable { performLongClick() }

    init {
        // The enclosing row owns the label, click and accessibility actions.
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        isClickable = true
        setOnLongClickListener {
            if (edits == null || cornerX != 0 || moving) false else {
                startMove()
                true
            }
        }
    }

    override fun performClick() = super.performClick() || (parent as? View)?.performClick() == true

    override fun onDraw(canvas: Canvas) {
        super.onDraw(canvas)
        if (drawable == null) return
        val r = minOf(context.dp(5).toFloat(), width / 6f, height / 6f)
        for (i in 0..3) {
            val x = if (i % 2 == 0) r * 1.5f else width - r * 1.5f
            val y = if (i < 2) r * 1.5f else height - r * 1.5f
            paint.color = Color.WHITE
            canvas.drawCircle(x, y, r, paint)
            paint.color = blue
            canvas.drawCircle(x, y, r * 0.65f, paint)
        }
    }

    private fun preview(value: Int) {
        if (pending == value) return
        pending = value
        (layoutParams as LinearLayout.LayoutParams).weight = value.toFloat()
        requestLayout()
    }

    private fun startMove() {
        moving = true
        alpha = 0.55f
        parent.requestDisallowInterceptTouchEvent(true)
    }

    private fun reset() {
        removeCallbacks(hold)
        parent?.requestDisallowInterceptTouchEvent(false)
        if (moving) edits?.move(null, false)
        alpha = 1f
        preview(percent)
        moving = false
        resizing = false
        edits = null
    }

    override fun onDetachedFromWindow() {
        reset()
        super.onDetachedFromWindow()
    }

    override fun onTouchEvent(event: MotionEvent): Boolean {
        val row = parent as? View ?: return false
        val bitmap = drawable ?: return false
        if (event.actionMasked == MotionEvent.ACTION_DOWN) {
            edits = begin()
            initialX = event.rawX
            initialY = event.rawY
            mouse = event.isFromSource(InputDevice.SOURCE_MOUSE)
            val zone = minOf(context.dp(24), width / 3, height / 3)
            fun edge(p: Float, size: Int) = when {
                p <= zone -> -1
                p >= size - zone -> 1
                else -> 0
            }
            cornerY = edge(event.y, height)
            cornerX = if (cornerY == 0) 0 else edge(event.x, width)
            // A touch in the body belongs to the note's ScrollView unless
            // held still. Mouse drags and the corners belong to this image.
            if (cornerX != 0 || mouse) parent.requestDisallowInterceptTouchEvent(true)
            else postDelayed(hold, ViewConfiguration.getLongPressTimeout().toLong())
            return true
        }
        val action = edits ?: return false
        val y = event.y + top + row.top
        when (event.actionMasked) {
            MotionEvent.ACTION_MOVE -> {
                val dx = event.rawX - initialX
                val dy = event.rawY - initialY
                if (!moving && !resizing && dx * dx + dy * dy > slop * slop) {
                    when {
                        cornerX != 0 -> resizing = true
                        mouse -> startMove()
                        else -> reset()
                    }
                }
                if (moving) action.move(y, false)
                if (resizing && row.width > 0) {
                    // A centered picture grows equally on its left and right.
                    val delta = if (abs(dx) >= abs(dy)) 2 * dx * cornerX
                        else dy * cornerY * bitmap.intrinsicWidth / bitmap.intrinsicHeight
                    val minimum = ceil(100f * context.dp(48) / row.width).toInt().coerceIn(1, 100)
                    preview((percent + 100f * delta / row.width).roundToInt().coerceIn(minimum, 100))
                }
            }
            MotionEvent.ACTION_UP -> {
                val move = moving
                val resize = resizing
                val value = pending
                reset()
                when {
                    move -> action.move(y, true)
                    resize -> if (value != percent) action.resize(value)
                    else -> performClick()
                }
            }
            MotionEvent.ACTION_CANCEL, MotionEvent.ACTION_POINTER_DOWN -> reset()
        }
        return true
    }
}

// TalkBack users can change width without a precision drag.
internal fun View.imageActions(percent: Int, begin: () -> ImageEdits) {
    val smaller = AccessibilityNodeInfo.AccessibilityAction(R.id.image_narrower, "Make image narrower")
    val larger = AccessibilityNodeInfo.AccessibilityAction(R.id.image_wider, "Make image wider")
    accessibilityDelegate = object : View.AccessibilityDelegate() {
        override fun onInitializeAccessibilityNodeInfo(host: View, info: AccessibilityNodeInfo) {
            super.onInitializeAccessibilityNodeInfo(host, info)
            info.text = context.getString(R.string.note_width, percent)
            if (percent > 1) info.addAction(smaller)
            if (percent < 100) info.addAction(larger)
        }

        override fun performAccessibilityAction(host: View, action: Int, args: Bundle?): Boolean = when (action) {
            smaller.id -> begin().resize((percent - 10).coerceAtLeast(1))
            larger.id -> begin().resize((percent + 10).coerceAtMost(100))
            else -> super.performAccessibilityAction(host, action, args)
        }
    }
}
