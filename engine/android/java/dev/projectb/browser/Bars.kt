package dev.projectb.browser

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.view.Gravity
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
 * Chromium's: an up arrow that opens the group's sheet; its tabs as the same 36dp tiles spaced
 * evenly, the active one ringed in the group's colour, so nothing moves on a switch; and + for a
 * new tab in the group. A tap on a tile goes to its tab, and on the active one does nothing; a
 * long press on any gives its card's menu. The active tile alone wears a 14dp × badge on its
 * corner, in the group's colour, a 32dp target that closes it (ux's call: the tile keeps its
 * size). More tabs than fit scroll sideways, the active one kept in view. Every other target is
 * 48dp; the strip is 48 and its hairline.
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
        setPadding(dp(4), 1, dp(4), 0)
        open.setOnClickListener { on.groupSheet() }
        addView(open, LayoutParams(dp(48), dp(48)))
        row.orientation = HORIZONTAL
        scroll.isHorizontalScrollBarEnabled = false
        // While they fit, the tiles spread evenly: a spacer of equal weight before each and after
        // the last, which take nothing once the tiles fill the strip and it scrolls.
        scroll.isFillViewport = true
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
        fun spacer() = row.addView(View(context), LayoutParams(0, dp(48), 1f))
        for (tab in members) {
            val id = tab.getLong("id")
            val on = id == active
            spacer()
            val slot = FrameLayout(context)
            val b = Tile(context, palette, tab, if (on) ring else null)
            asButton(b, if (on) tabLabel(tab) else "Go to ${tabLabel(tab)}")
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
            row.addView(slot, if (on) LayoutParams(dp(58), dp(48)).apply { marginEnd = -dp(10) } else LayoutParams(dp(48), dp(48)))
        }
        spacer()
        // The active tab scrolled into view.
        activeView?.let { v -> scroll.post { scroll.requestChildRectangleOnScreen(row, android.graphics.Rect(v.left, 0, v.right, v.height), false) } }
    }

    /** A tab's tile: its favicon, 24dp, in a 36dp square, ringed 1.5dp in ring for the active one. */
    private class Tile(context: Context, private val palette: Palette, tab: JSONObject, private val ring: Int?) :
        FrameLayout(context) {
        private val paint = Paint(Paint.ANTI_ALIAS_FLAG)

        init {
            setWillNotDraw(false)
            isClickable = true
            addView(FaviconView(context, palette, 24f).apply { set(tab) }, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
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
