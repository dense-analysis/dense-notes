package app.densenotes

import android.app.AlertDialog
import android.app.Instrumentation
import android.graphics.Bitmap
import android.graphics.RectF
import android.os.SystemClock
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.WindowManager
import android.widget.ImageView
import java.io.ByteArrayOutputStream
import java.util.concurrent.FutureTask
import kotlin.math.abs

internal fun Instrumentation.pictureViewerChecks() = withEditorWindow { host ->
    fun <T> ui(block: () -> T): T {
        val task = FutureTask(block)
        runOnMainSync(task)
        return task.get()
    }
    fun View.find(description: String): View? {
        if (contentDescription == description) return this
        if (this is ViewGroup) {
            for (i in 0 until childCount) getChildAt(i).find(description)?.let { return it }
        }
        return null
    }
    val png = ByteArrayOutputStream().apply {
        Bitmap.createBitmap(400, 80, Bitmap.Config.ARGB_8888).compress(Bitmap.CompressFormat.PNG, 100, this)
    }.toByteArray()
    var removed = 0
    fun open() = ui { host.mediaDialog("Picture", 1f, { png }, remove = { removed++ }) }
    val dialog = open()
    try {
        val window = checkNotNull(dialog.window)
        val root = window.decorView
        val image = ui { root.find("Picture") as ImageView }
        val start = SystemClock.uptimeMillis()
        while (!ui { image.isLaidOut && image.drawable != null }) {
            check(SystemClock.uptimeMillis() - start < 20_000) { "Image never loaded" }
            SystemClock.sleep(50)
        }
        ui {
            check(dialog !is AlertDialog && window.attributes.flags and WindowManager.LayoutParams.FLAG_SECURE != 0)
            check(image.width == root.width && image.height == root.height)
            val displayed = RectF(image.drawable.bounds)
            image.imageMatrix.mapRect(displayed)
            check(abs(displayed.width() / displayed.height() - 5f) < .01f)
            check(abs(displayed.centerX() - image.width / 2f) <= 1f)
            check(abs(displayed.centerY() - image.height / 2f) <= 1f)
            val viewer = image.parent as View
            val x = image.width / 2f
            val y = image.height / 2f
            val start = SystemClock.uptimeMillis()
            fun gesture(at: Long, drag: Boolean = false) {
                fun touch(action: Int, elapsed: Long, xPos: Float) {
                    val event = MotionEvent.obtain(at, at + elapsed, action, xPos, y, 0)
                    try { check(viewer.dispatchTouchEvent(event)) } finally { event.recycle() }
                }
                touch(MotionEvent.ACTION_DOWN, 0, x)
                if (drag) touch(MotionEvent.ACTION_MOVE, 30, x / 2)
                touch(MotionEvent.ACTION_UP, 60, if (drag) x / 2 else x)
            }
            gesture(start)
            gesture(start + 160)
            check(image.scaleX > 1f && image.scaleX == image.scaleY)
            gesture(start + 800, drag = true)
            check(image.translationX < 0 && image.translationY == 0f)
            gesture(start + 1600)
            gesture(start + 1760)
            check(image.scaleX == 1f && image.scaleY == 1f && image.translationX == 0f)
            check(root.find("Close")!!.performClick() && !dialog.isShowing && removed == 0)
        }
    } finally {
        ui { dialog.dismiss() }
    }
    val tap = open()
    ui {
        check(tap.window!!.decorView.find("Remove image")!!.performClick())
        check(removed == 1 && !tap.isShowing)
    }
    val key = open()
    ui {
        for (action in listOf(KeyEvent.ACTION_DOWN, KeyEvent.ACTION_UP)) {
            check(key.dispatchKeyEvent(KeyEvent(action, KeyEvent.KEYCODE_FORWARD_DEL)))
        }
        check(removed == 2 && !key.isShowing)
    }
}
