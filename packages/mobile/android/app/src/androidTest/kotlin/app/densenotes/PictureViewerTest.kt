package app.densenotes

import android.app.AlertDialog
import android.app.Dialog
import android.app.Instrumentation
import android.graphics.Bitmap
import android.graphics.RectF
import android.os.Build
import android.os.SystemClock
import android.view.ContextThemeWrapper
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.WindowInsets
import android.widget.ImageView
import android.widget.TextView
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
        if (contentDescription == description || this is TextView && text.toString() == description) return this
        if (this is ViewGroup) {
            for (i in 0 until childCount) getChildAt(i).find(description)?.let { return it }
        }
        return null
    }
    val png = ByteArrayOutputStream().apply {
        Bitmap.createBitmap(400, 80, Bitmap.Config.ARGB_8888).compress(Bitmap.CompressFormat.PNG, 100, this)
    }.toByteArray()
    var removed = 0
    fun open(blocked: Boolean) = ui {
        host.window.checkCaptureBlocked(blocked)
        // An alert's themed context wraps the activity.
        val themed = ContextThemeWrapper(host, R.style.AppTheme)
        checkNotNull(AlertDialog.Builder(themed).privateDialog().window).checkCaptureBlocked(blocked)
        host.mediaDialog("Picture", 1f, { png }, remove = { removed++ }) as PictureViewer
    }
    fun PictureViewer.ask(): Dialog {
        check(window!!.decorView.find("Remove image")!!.performClick())
        return checkNotNull(confirmation).also { check(it.isShowing) }
    }
    @Suppress("DEPRECATION")
    fun back(dialog: Dialog) = dialog.onBackPressed()
    val dialog = open(false)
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
            check(!window.isFloating)
            window.checkCaptureBlocked(false)
            check(root.find("Close") == null)
            @Suppress("DEPRECATION")
            check(root.systemUiVisibility and View.SYSTEM_UI_FLAG_HIDE_NAVIGATION == 0)
            if (Build.VERSION.SDK_INT >= 30) {
                val navigation = WindowInsets.Type.navigationBars()
                val bars = root.rootWindowInsets
                if (bars.getInsetsIgnoringVisibility(navigation) != android.graphics.Insets.NONE) {
                    check(bars.isVisible(navigation))
                }
            }
            val bin = checkNotNull(root.find("Remove image"))
            val safe = bin.parent as View
            check(image.width == safe.width - safe.paddingLeft - safe.paddingRight)
            check(image.height == safe.height - safe.paddingTop - safe.paddingBottom)
            check(bin.width >= host.dp(48) && bin.height >= host.dp(48))
            check(abs(bin.left + bin.right - 2 * safe.paddingLeft - image.width) <= 1)
            check(safe.height - safe.paddingBottom - bin.bottom == host.dp(12))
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
            back(dialog)
            check(!dialog.isShowing && removed == 0)
        }
    } finally {
        ui { dialog.dismiss() }
    }
    ui {
        host.window.setCaptureBlocked(true)
        // Detached previews have no activity window to inherit from.
        val detached = ContextThemeWrapper(targetContext, R.style.AppTheme)
        checkNotNull(AlertDialog.Builder(detached).privateDialog().window).checkCaptureBlocked(false)
    }
    val tap = open(true)
    try {
        val prompt = ui { tap.ask() }
        waitForIdleSync()
        ui {
            val window = checkNotNull(prompt.window)
            check(removed == 0 && tap.isShowing && prompt.isShowing)
            checkNotNull(tap.window).checkCaptureBlocked(true)
            window.checkCaptureBlocked(true)
            check(window.attributes.gravity and android.view.Gravity.BOTTOM == android.view.Gravity.BOTTOM)
            val cancel = checkNotNull(window.decorView.find("Cancel"))
            val confirm = checkNotNull(window.decorView.find("Remove from note"))
            check(cancel.height >= host.dp(48) && confirm.height >= host.dp(48))
            check(cancel.performClick() && !prompt.isShowing && tap.isShowing && removed == 0)
            val again = tap.ask()
            back(again)
            check(!again.isShowing && tap.isShowing && removed == 0)
            val last = tap.ask()
            check(last.window!!.decorView.find("Remove from note")!!.performClick())
            check(!tap.isShowing && !last.isShowing && removed == 1)
        }
    } finally {
        ui { tap.dismiss() }
    }
    ui { host.window.setCaptureBlocked(false) }
    val key = open(false)
    ui {
        for (action in listOf(KeyEvent.ACTION_DOWN, KeyEvent.ACTION_UP)) {
            check(key.dispatchKeyEvent(KeyEvent(action, KeyEvent.KEYCODE_FORWARD_DEL)))
        }
        val prompt = checkNotNull(key.confirmation)
        checkNotNull(key.window).checkCaptureBlocked(false)
        checkNotNull(prompt.window).checkCaptureBlocked(false)
        check(removed == 1 && key.isShowing && prompt.isShowing)
        key.dismiss()
        check(!prompt.isShowing && removed == 1)
    }
}
