package dev.projectb.browser

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
import android.widget.LinearLayout
import android.widget.TextView
import org.json.JSONObject

/**
 * A bar of the shell, its hairline on its top edge, or its bottom edge for the address bar on
 * top: 1dp of --line, inside the bar's own height.
 */
open class Bar(context: Context) : LinearLayout(context) {
    var lineOnTop = true
        set(v) { field = v; invalidate() }
    var line = 0
        set(v) { field = v; invalidate() }
    private val paint = Paint()

    init {
        setWillNotDraw(false)
        orientation = HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
    }

    override fun dispatchDraw(canvas: Canvas) {
        super.dispatchDraw(canvas)
        paint.color = line
        val y = if (lineOnTop) 0f else height - 1f
        canvas.drawRect(0f, y, width.toFloat(), y + 1f, paint)
    }
}

/**
 * The group strip, while the active tab is in a group, as the web shell's Strip.svelte and
 * Chromium's: an up arrow that opens the group's sheet; its tabs as the same 36dp tiles from the
 * left, 4dp apart, the active one ringed in the group's colour, so nothing moves on a switch,
 * and a new tab's tile goes at the end, so nothing moves as one opens either; and + for a new
 * tab in the group, at the far end. A tap on a tile goes to its tab, and on the active one does
 * nothing; a long press on any gives its card's menu. Any tile swiped up closes its tab
 * (docs/ux-guide.md, "The phone"), the tiles after it easing into its place; the active tile
 * also wears a 14dp × badge on its corner, in the group's colour, a 32dp target that closes it
 * (ux's call: the tile keeps its size), for whoever doesn't know the swipe. More tabs than fit
 * scroll sideways, the active one kept in view. Every other target is 48dp; the strip is 48 and
 * its hairline.
 */
@SuppressLint("ViewConstructor")
class Strip(context: Context, private val on: Actions) : Bar(context) {
    interface Actions {
        fun groupSheet()
        fun pick(id: Long)
        fun closeTab(id: Long)
        fun newTabInGroup()
        fun card(id: Long)
    }

    private val open = IconButton(context, "up", "Group")
    private val add = IconButton(context, "plus", "New tab in group")
    private val row = LinearLayout(context)
    private val scroll = HorizontalScrollView(context)

    init {
        // 4dp at the end alone, + over the toolbar's ⋮: on a 411dp phone 4dp at each end left
        // the tiles 307dp, and six need 308, so the sixth tab scrolled them all (ux, 2026-12-22).
        setPadding(0, 1, dp(4), 0)
        open.setOnClickListener { on.groupSheet() }
        addView(open, LayoutParams(dp(48), dp(48)))
        row.orientation = HORIZONTAL
        scroll.isHorizontalScrollBarEnabled = false
        scroll.addView(row)
        addView(scroll, LayoutParams(0, dp(48), 1f))
        add.setOnClickListener { on.newTabInGroup() }
        addView(add, LayoutParams(dp(48), dp(48)))
    }

    fun show(palette: Palette, group: JSONObject, members: List<JSONObject>, active: Long) {
        setBackgroundColor(palette.bar)
        line = palette.line
        val name = Switcher.groupLabel(group)
        val ring = palette.item(group.optString("color", "#34404f"))
        open.ink = palette.icon
        open.press = palette.press
        open.contentDescription = "Group $name"
        open.invalidate()
        add.ink = palette.icon
        add.press = palette.press
        add.invalidate()
        contentDescription = "Group $name"
        row.removeAllViews()
        var activeView: View? = null
        // A tile swiped up closed its tab: those after it ease into its place, from a slot along.
        val gone = closing?.takeIf { c -> members.none { it.getLong("id") == c.first } }?.second ?: -1
        closing = null
        for ((i, tab) in members.withIndex()) {
            val id = tab.getLong("id")
            val on = id == active
            val slot = Slot(context, id)
            val b = Tile(context, palette, tab, if (on) ring else null)
            asButton(b, withSound(if (on) tabLabel(tab) else "Go to ${tabLabel(tab)}", tab))
            b.isSelected = on
            b.setOnClickListener { if (!on) this.on.pick(id) }
            b.setOnLongClickListener { this.on.card(id); true }
            slot.addView(b, FrameLayout.LayoutParams(dp(48), dp(48), Gravity.START))
            if (on) {
                // The badge reaches 10dp past the slot, into the gap after it: the slot is that
                // much wider, and a negative end margin keeps the tiles' spacing.
                slot.addView(Badge(context, ring).apply {
                    asButton(this, "Close ${tabLabel(tab)}")
                    setOnClickListener { this@Strip.on.closeTab(id) }
                }, FrameLayout.LayoutParams(dp(32), dp(20), Gravity.TOP or Gravity.START).apply { marginStart = dp(26) })
                activeView = slot
            }
            // 4dp between slots; the active one's badge reaches 10dp past it, short of the next
            // tile's picture, 6dp into its slot.
            row.addView(slot, (if (on) LayoutParams(dp(58), dp(48)).apply { marginEnd = -dp(10) } else LayoutParams(dp(48), dp(48))).apply {
                if (i > 0) marginStart = dp(4)
            })
            if (gone in 0..i && Motion.ms(context) > 0) {
                slot.translationX = dpf(52) * (if (layoutDirection == LAYOUT_DIRECTION_RTL) -1 else 1)
                slot.animate().translationX(0f).setDuration(Motion.ms(context)).setInterpolator(Motion.ease).start()
            }
        }
        // The active tile scrolled into view, the tile alone: its badge reaches 10dp past its
        // slot, and six tiles on a 411dp phone fit but for that, so the strip mustn't scroll for
        // it, or the tiles shift as the sixth tab opens (ux, 2026-12-22). A tap there is +'s.
        activeView?.let { v -> scroll.post { scroll.requestChildRectangleOnScreen(row, (if (v.layoutDirection == LAYOUT_DIRECTION_RTL) android.graphics.Rect(v.right - dp(48), 0, v.right, v.height) else android.graphics.Rect(v.left, 0, v.left + dp(48), v.height)), false) } }
    }

    // The tab a swipe up is closing, and its place in the strip, for show() after it to ease
    // the tiles after it into that place.
    private var closing: Pair<Long, Int>? = null

    /**
     * A tile's slot, which a swipe up closes (SwipeAway: its slop, its fling, sideways left to
     * the strip's scroll). Past the slop a picture of the tile rides up with the finger in the
     * window's overlay, over the page, as a lifted switcher card does, the slot left empty; past
     * half the tile's height, 18dp, it is armed, at half, with a tick. Let go armed, or flung, it
     * slides up and fades and the tab closes; short, it eases back. With reduced motion it
     * closes on the lift past 18dp.
     */
    private inner class Slot(context: Context, private val id: Long) : FrameLayout(context) {
        private var root: View? = null
        private var ghost: android.graphics.drawable.BitmapDrawable? = null
        private var home = android.graphics.Rect()
        private var lifted = 0f
        private var anim: android.animation.ValueAnimator? = null
        private val swipe = SwipeAway(this, { listOf("up") }, { _, _ -> close() }, follow = false,
            reach = { dpf(18) }, progress = { _, d -> follow(d) }, armed = { _, on -> ghost?.alpha = if (on) 128 else 255; root?.invalidate() },
            back = { glide(0f, 255) { gone() } }, held = { on, moved -> if (!on && moved) cancelPendingInputEvents() })

        override fun onInterceptTouchEvent(e: MotionEvent) = swipe.onIntercept(e)

        @SuppressLint("ClickableViewAccessibility")
        override fun onTouchEvent(e: MotionEvent) = swipe.onTouch(e)

        private fun follow(d: Float) {
            if (ghost == null) {
                anim?.cancel()
                val tile = getChildAt(0)
                // The press is a swipe now: no long press, and no pressed shade in its picture.
                tile.cancelLongPress()
                tile.isPressed = false
                tile.jumpDrawablesToCurrentState()
                val bmp = android.graphics.Bitmap.createBitmap(tile.width, tile.height, android.graphics.Bitmap.Config.ARGB_8888)
                tile.draw(Canvas(bmp))
                val r = rootView
                val ra = IntArray(2)
                val at = IntArray(2)
                r.getLocationOnScreen(ra)
                tile.getLocationOnScreen(at)
                home.set(at[0] - ra[0], at[1] - ra[1], at[0] - ra[0] + tile.width, at[1] - ra[1] + tile.height)
                root = r
                ghost = android.graphics.drawable.BitmapDrawable(resources, bmp).also { r.overlay.add(it) }
                for (i in 0 until childCount) getChildAt(i).alpha = 0f
            }
            lifted = maxOf(0f, d)
            place(lifted, ghost!!.alpha)
        }

        private fun place(up: Float, alpha: Int) {
            val g = ghost ?: return
            g.setBounds(home.left, (home.top - up).toInt(), home.right, (home.bottom - up).toInt())
            g.alpha = alpha
            root?.invalidate()
        }

        private fun glide(to: Float, alpha: Int, end: () -> Unit) {
            val from = lifted
            val fa = ghost?.alpha ?: 255
            anim = android.animation.ValueAnimator.ofFloat(0f, 1f).apply {
                duration = Motion.ms(context)
                interpolator = Motion.ease
                addUpdateListener {
                    val f = it.animatedValue as Float
                    lifted = from + (to - from) * f
                    place(lifted, (fa + (alpha - fa) * f).toInt())
                }
                addListener(object : android.animation.AnimatorListenerAdapter() {
                    override fun onAnimationEnd(a: android.animation.Animator) = end()
                })
                start()
            }
        }

        private fun gone() {
            ghost?.let { root?.overlay?.remove(it) }
            ghost = null
            root = null
            for (i in 0 until childCount) getChildAt(i).alpha = 1f
        }

        private fun close() {
            closing = id to row.indexOfChild(this)
            if (ghost == null || Motion.ms(context) == 0L) {
                gone()
                on.closeTab(id)
                return
            }
            glide(lifted + home.height() + dpf(24), 0) {
                gone()
                on.closeTab(id)
            }
        }

        override fun onDetachedFromWindow() {
            super.onDetachedFromWindow()
            anim?.cancel()
            gone()
        }
    }

    /** A tab's tile: its favicon, 24dp, in a 36dp square, ringed 1.5dp in ring for the active one. */
    private class Tile(context: Context, private val palette: Palette, tab: JSONObject, private val ring: Int?) :
        FrameLayout(context) {
        private val paint = Paint(Paint.ANTI_ALIAS_FLAG)

        init {
            setWillNotDraw(false)
            isClickable = true
            addView(FaviconView(context, palette, 24f).apply { badge = palette.bar; set(tab) }, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        }

        override fun onDraw(canvas: Canvas) {
            val l = (width - dpf(36)) / 2
            val t = (height - dpf(36)) / 2
            if (isPressed) {
                paint.style = Paint.Style.FILL
                paint.color = palette.press
                canvas.drawRoundRect(l, t, l + dpf(36), t + dpf(36), dpf(8), dpf(8), paint)
            }
            if (ring != null) {
                paint.style = Paint.Style.STROKE
                paint.strokeWidth = dpf(1.5f)
                paint.color = ring
                val h = dpf(0.75f)
                canvas.drawRoundRect(l + h, t + h, l + dpf(36) - h, t + dpf(36) - h, dpf(8), dpf(8), paint)
            }
        }

        override fun drawableStateChanged() {
            super.drawableStateChanged()
            invalidate()
        }
    }

    /** The active tile's ×: a 14dp circle in the group's colour, a white × on it, half over the
     *  ring's top-end corner (5dp out each way), in a target 32dp wide and 20 tall from 26dp
     *  into the slot, so it stays clear of the tile's centre and a tap there never closes it. */
    private class Badge(context: Context, private val color: Int) : View(context) {
        private val paint = Paint(Paint.ANTI_ALIAS_FLAG)

        init {
            isClickable = true
        }

        override fun onDraw(canvas: Canvas) {
            // The ring's corner is 6dp in from the slot's top and end; the badge's centre is 2dp
            // inside that, so its edge reaches 5dp past it: 40dp into the slot, 14 into the target.
            val cx = if (layoutDirection == LAYOUT_DIRECTION_RTL) width - dpf(14) else dpf(14)
            val cy = dpf(8)
            paint.style = Paint.Style.FILL
            paint.color = color
            canvas.drawCircle(cx, cy, dpf(7), paint)
            paint.style = Paint.Style.STROKE
            paint.strokeWidth = dpf(1.5f)
            paint.strokeCap = Paint.Cap.ROUND
            paint.color = android.graphics.Color.WHITE
            val d = dpf(2.5f)
            canvas.drawLine(cx - d, cy - d, cx + d, cy + d, paint)
            canvas.drawLine(cx - d, cy + d, cx + d, cy - d, paint)
        }
    }
}

/** The last run's crash, in a line over the toolbar until it is dismissed. */
class CrashBar(context: Context, private val dismiss: () -> Unit, private val details: () -> Unit) : Bar(context) {
    private val text = label(context, 12f, 0).apply { maxLines = 2; setSingleLine(false) }
    private val detailsButton = TextView(context)
    private val button = TextView(context)

    init {
        setPadding(dp(16), 1, dp(4), 0)
        addView(text, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        // Details opens the whole report in a tab, to read before choosing to share it
        // (docs/crash-and-error-reports.md).
        detailsButton.text = "Details"
        detailsButton.gravity = Gravity.CENTER
        detailsButton.setPadding(dp(12), 0, dp(12), 0)
        detailsButton.isClickable = true
        detailsButton.setOnClickListener { details() }
        asButton(detailsButton, "Details")
        addView(detailsButton, LayoutParams(LayoutParams.WRAP_CONTENT, dp(48)))
        button.text = "Dismiss"
        button.gravity = Gravity.CENTER
        button.setPadding(dp(16), 0, dp(16), 0)
        button.isClickable = true
        button.setOnClickListener { dismiss() }
        asButton(button, "Dismiss")
        addView(button, LayoutParams(LayoutParams.WRAP_CONTENT, dp(48)))
    }

    fun show(palette: Palette, log: String) {
        setBackgroundColor(palette.bar)
        line = palette.line
        text.setTextColor(palette.text)
        text.text = "Project B crashed last time. The log is at $log"
        button.setTextColor(palette.muted)
        detailsButton.setTextColor(palette.muted)
    }
}

/**
 * The slim bar over an installed app's page while it shows another site, as when signing in, as
 * the web shell's AppBar.svelte: that site's host, cut at its start, as the end of a host is
 * whose it is, the word for one that isn't safe before it, and a close that goes back to the app.
 */
@SuppressLint("ViewConstructor")
class AppBar(context: Context, private val close: () -> Unit) : Bar(context) {
    private val button = IconButton(context, "close", "Close")
    private val mark = IconView(context, "warn", 0, 16f)
    private val word = label(context, 15f, 0)
    private val host = label(context, 15f, 0)

    init {
        lineOnTop = false
        button.setOnClickListener { close() }
        host.ellipsize = android.text.TextUtils.TruncateAt.START
        addView(button, LayoutParams(dp(48), dp(48)))
        addView(mark, LayoutParams(dp(16), dp(16)).apply { marginStart = dp(8) })
        addView(word, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply { marginStart = dp(4) })
        addView(host, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply {
            marginStart = dp(8)
            marginEnd = dp(16)
        })
    }

    fun show(palette: Palette, tab: JSONObject, name: String) {
        setBackgroundColor(palette.bar)
        line = palette.line
        button.ink = palette.icon
        button.press = palette.press
        asButton(button, "Back to $name")
        val refused = tab.optJSONObject("notice")?.optString("kind")
        val said = when {
            tab.optJSONObject("danger") != null -> "Dangerous"
            refused == "certificate" || refused == "http" -> "Not secure"
            tab.optString("connection").let { it.isNotEmpty() && it != "secure" } -> "Not secure"
            else -> ""
        }
        mark.color = palette.danger
        mark.visibility = if (said.isEmpty()) GONE else VISIBLE
        word.text = said
        word.setTextColor(palette.danger)
        word.visibility = mark.visibility
        host.text = hostOf(tab.optString("url"))
        host.setTextColor(palette.text)
    }
}
