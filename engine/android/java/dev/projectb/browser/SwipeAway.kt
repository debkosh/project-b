package dev.projectb.browser

import android.view.HapticFeedbackConstants
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import kotlin.math.abs
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.sign

/**
 * The web shell's ui/swipeAway.js, natively (docs/ux-guide.md, "Swipes and drags"): past an
 * 8dp slop, so a tap on a view's buttons never drags it, the drag locks to the way that won,
 * one of [ways] ("down", "sideways", "up"), never diagonally; a finger that goes another way
 * first is left alone. Past [reach] it is armed, with a light tick, and back short of it it
 * isn't, with none. Let go armed, or flung that way at half a dp a millisecond, it acts:
 * [close] of the way and the distance gone; let go short, it eases back.
 *
 * With [follow] the view itself follows the finger, is armed with its contents at half their
 * opacity, its surface solid over what is under it, slides off
 * and fades as it closes, and eases back short; reach is then half its height down or up and
 * a third of its width sideways. A gesture that draws its own feedback, as the bar's tab
 * switch or pull to reload, gives follow false and is told instead: [progress] as the finger
 * moves, the distance that way in px (sideways signed, to the right positive; down or up may
 * go below 0, the other way); [armed] as it crosses reach; [back] let go short, to ease its
 * own drawing back; and close at once. With reduced motion nothing follows and it is told
 * nothing as it moves: a following view closes past the slop, another acts on the lift past
 * reach. [held] is told as a press starts and ends, and whether it dragged. A following view
 * given [lift] rides that many dp higher while it is dragged, over the bars beside it, as the
 * web's lifted ones do, and comes down as it settles or goes.
 *
 * The view hands it every touch: from onInterceptTouchEvent, whose answer it returns, true
 * once the drag has its way so the view takes the rest; and from onTouchEvent.
 */
class SwipeAway(
    private val view: View,
    private val ways: () -> List<String>,
    private val close: (String, Float) -> Unit,
    private val follow: Boolean = true,
    private val reach: ((String) -> Float)? = null,
    private val progress: (String, Float) -> Unit = { _, _ -> },
    private val armed: (String, Boolean) -> Unit = { _, _ -> },
    private val back: (String) -> Unit = {},
    private val held: (Boolean, Boolean) -> Unit = { _, _ -> },
    private val lift: Float = 0f,
) {
    private var x0 = 0f
    private var y0 = 0f
    private var down = false
    // null until the slop is passed; "" for a way not ours, left alone.
    private var way: String? = null
    private var lit = false
    private var lastAt = 0L
    private var lastPos = 0f
    private var speed = 0f
    private var going = false

    private fun still() = Motion.ms(view.context) == 0L
    private fun reachOf(w: String) = reach?.invoke(w) ?: if (w == "sideways") view.width / 3f else view.height / 2f
    private fun along(w: String, x: Float, y: Float) = when (w) { "sideways" -> x; "up" -> -y; else -> y }
    private fun pos(e: MotionEvent) = if (way == "sideways") e.rawX else e.rawY

    fun onIntercept(e: MotionEvent): Boolean {
        handle(e)
        return way != null && way != ""
    }

    fun onTouch(e: MotionEvent): Boolean {
        handle(e)
        return true
    }

    private fun handle(e: MotionEvent) {
        when (e.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                if (going) return
                x0 = e.rawX
                y0 = e.rawY
                down = true
                way = null
                lit = false
                speed = 0f
                held(true, false)
            }
            MotionEvent.ACTION_MOVE -> if (down) move(e)
            MotionEvent.ACTION_UP -> if (down) up(e)
            MotionEvent.ACTION_CANCEL -> if (down) cancel()
        }
    }

    private fun move(e: MotionEvent) {
        if (way == "") return
        val x = e.rawX - x0
        val y = e.rawY - y0
        if (way == null) {
            if (hypot(x, y) < view.dpf(SLOP)) return
            val won = if (abs(x) >= abs(y)) "sideways" else if (y > 0) "down" else "up"
            if (won !in ways()) {
                way = ""
                return
            }
            way = won
            view.parent?.requestDisallowInterceptTouchEvent(true)
            if (follow && !still()) view.translationZ = view.dpf(lift)
            lastAt = e.eventTime
            lastPos = pos(e)
            if (still() && follow) {
                down = false
                held(false, true)
                close(won, along(won, x, y))
                return
            }
        }
        val w = way ?: return
        val t = e.eventTime
        val p = pos(e)
        if (t > lastAt) speed = (p - lastPos) / view.dpf(1) / (t - lastAt)
        lastAt = t
        lastPos = p
        if (still()) return
        val d = along(w, x, y)
        // Told first, so reach can depend on what the move found, as a tab that way.
        if (!follow) progress(w, d)
        val on = abs(d) > reachOf(w) && (w == "sideways" || d > 0)
        if (follow) {
            val shown = if (w == "sideways") d else max(0f, d) * (if (w == "up") -1f else 1f)
            if (w == "sideways") view.translationX = shown else view.translationY = shown
            if (on != lit) contents(if (on) 0.5f else 1f, 100)
        }
        if (on != lit) {
            lit = on
            if (on) view.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
            if (!follow) armed(w, on)
        }
    }

    private fun up(e: MotionEvent) {
        down = false
        val w = way
        val moved = w != null && w != ""
        held(false, moved)
        if (!moved) return
        val d = along(w!!, e.rawX - x0, e.rawY - y0)
        // Only while the finger still moved as it lifted, not after it stopped.
        val v = if (e.eventTime - lastAt > STOPPED) 0f else if (w == "up") -speed else speed
        val swiped = if (w == "sideways") abs(d) > reachOf(w) || (abs(v) > FLING && sign(v) == sign(d))
        else d > reachOf(w) || (!still() && v > FLING && d > 0)
        // With reduced motion there was no armed tick: it ticks as it acts.
        if (swiped && still()) view.performHapticFeedback(HapticFeedbackConstants.CLOCK_TICK)
        if (!follow) {
            if (swiped) close(w, d) else back(w)
            return
        }
        val ms = Motion.ms(view.context)
        if (!swiped) {
            view.animate().translationX(0f).translationY(0f).setDuration(ms).setInterpolator(Motion.ease)
                .withEndAction { view.translationZ = 0f }.start()
            contents(1f, ms)
            return
        }
        going = true
        val a = view.animate().alpha(0f).setDuration(ms).setInterpolator(Motion.ease)
        if (w == "sideways") a.translationX(sign(d) * (view.rootView.width.toFloat()))
        else a.translationY((if (w == "up") -1 else 1) * (view.height + view.dpf(24)))
        a.withEndAction {
            going = false
            view.translationX = 0f
            view.translationY = 0f
            view.translationZ = 0f
            view.alpha = 1f
            contents(1f, 0)
            close(w, d)
        }.start()
    }

    private fun cancel() {
        down = false
        val w = way
        val moved = w != null && w != ""
        held(false, moved)
        if (!moved) return
        if (!follow) {
            back(w!!)
            return
        }
        view.animate().translationX(0f).translationY(0f).setDuration(Motion.ms(view.context)).setInterpolator(Motion.ease)
            .withEndAction { view.translationZ = 0f }.start()
        contents(1f, Motion.ms(view.context))
    }

    // Armed, a following view's contents fade, its surface staying solid over what is under it:
    // a surface at half mixed its words with those beneath. A view with no children fades whole.
    private fun contents(a: Float, ms: Long) {
        val g = view as? ViewGroup
        if (g == null || g.childCount == 0) {
            view.animate().alpha(a).setDuration(ms).start()
            return
        }
        for (i in 0 until g.childCount) g.getChildAt(i).animate().alpha(a).setDuration(ms).start()
    }

    // The slop, the fling and the stop every phone drag shares, as the switcher's cards'.
    companion object {
        const val SLOP = 8
        const val FLING = 0.5f
        // A finger still this long before it lifts was not flung, in ms.
        const val STOPPED = 100L
    }
}
