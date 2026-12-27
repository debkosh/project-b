package dev.projectb.browser

import android.os.SystemClock
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View

/**
 * The first half second of a question, in which its answers take no press: the page chooses
 * when it asks, so a tap meant for the page could land on Allow. The web shells' is
 * sdk/question.js, and this is the same: it runs from when the question has come to rest and
 * starts again as the window comes back to the front, and as anything over the window closes,
 * which the question may have lain under. One drawn again as the phone goes dark or light waits
 * REDRAWN, so that its new colours have been seen. A finger or a mouse that comes too early
 * does nothing, not even on the way up, and starts it again. Enter, Space and a screen
 * reader's press that come too early do nothing but leave it running, and a screen reader is
 * told once it is over. A key held down since before the question presses nothing. Back is
 * not the question's and works at once.
 *
 * The question's own root view gives it what it is given: touch, key and windowFocus. An answer
 * asks early() first, which only a screen reader's press gets to before the time. voice is the view
 * a screen reader is told through: Android passes nothing on from one marked not important to it,
 * as the root is.
 */
class Wait(private val root: View, private val voice: () -> View) {
    private var until = SystemClock.uptimeMillis() + MS
    private var dropping = false
    private var keyDown = false
    private var missed = false
    private var told = false

    init { all.add(this) }

    private val waiting get() = SystemClock.uptimeMillis() < until

    /** Starts the time again. It never ends sooner for that than it would have. */
    fun start(ms: Long = MS) {
        until = maxOf(until, SystemClock.uptimeMillis() + ms)
        if (missed) tell()
    }

    /** Whether the question keeps this touch from its answers: the whole of one that began too early. */
    fun touch(e: MotionEvent): Boolean {
        if (e.actionMasked == MotionEvent.ACTION_DOWN) {
            dropping = waiting
            if (dropping) start()
        }
        return dropping
    }

    /** Whether the question keeps this key from its answers. */
    fun key(e: KeyEvent): Boolean {
        if (e.keyCode !in PRESSES) return false
        if (e.action == KeyEvent.ACTION_DOWN && e.repeatCount == 0) {
            keyDown = !waiting
            if (!keyDown) miss()
            return !keyDown
        }
        val ours = keyDown
        if (e.action == KeyEvent.ACTION_UP) keyDown = false
        return !ours || e.repeatCount > 0
    }

    fun windowFocus(on: Boolean) {
        if (on) start()
    }

    /** Whether a press on an answer comes too early: a screen reader's, as it touches nothing. */
    fun early(): Boolean = waiting.also { if (it) miss() }

    private fun miss() {
        missed = true
        tell()
    }

    // As the time is up, so what is said is true when it is heard; once for a question.
    private fun tell() {
        if (told) return
        root.removeCallbacks(say)
        root.postDelayed(say, until - SystemClock.uptimeMillis() + 1)
    }

    private val say = Runnable {
        if (told || !root.isAttachedToWindow) return@Runnable
        told = true
        voice().announceForAccessibility("Too soon, so nothing was chosen. Tap again.")
    }

    companion object {
        const val MS = 500L
        /** For a question drawn again in the phone's new colours: time for the phone to have shown them. */
        const val REDRAWN = 1000L
        // Every one whose question is still there: a question holds its own.
        private val all = java.util.Collections.newSetFromMap(java.util.WeakHashMap<Wait, Boolean>())

        /** Something over a window has closed (Over). */
        fun again() = all.forEach {
            // It is asked anew, so "Too soon" is said again.
            if (it.told) it.missed = false
            it.told = false
            it.start()
        }

        private val PRESSES = setOf(KeyEvent.KEYCODE_ENTER, KeyEvent.KEYCODE_NUMPAD_ENTER, KeyEvent.KEYCODE_DPAD_CENTER, KeyEvent.KEYCODE_SPACE)
    }
}
