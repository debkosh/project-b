package dev.projectb.browser

import android.content.Context
import android.graphics.drawable.GradientDrawable
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.widget.FrameLayout
import android.widget.ImageView
import android.widget.LinearLayout
import org.json.JSONObject

/**
 * An extension's popup on a phone, over either Mobile shell: a head with the extension's icon and
 * name, so no popup passes for a screen of ours, and its page under it, as tall as the page
 * asks for up to 85% of the window. Nothing behind is dimmed: seeing the page change is why it
 * is a sheet. A swipe down on the head closes it, as does a press beside it, which the page
 * doesn't get. It isn't a [Sheet]: a page draws under the app's views, so nothing may lie over it.
 */
class ExtensionSheet(context: Context, name: String, icon: String, surface: Int, dark: Boolean, private val host: Host) : FrameLayout(context) {
    interface Host {
        fun close()
        /** The extension's row in Settings, with all there is to change about it. */
        fun details()
        /** The page is drawn px below its place, which may be new. */
        fun moved(px: Int)
    }

    private val palette = Palette(JSONObject(if (dark) DARK else LIGHT))
    private var asked = 0
    private var over: Over? = null
    // Over the page's place until it has drawn there: with nothing, what is behind shows through.
    private val cover = View(context).apply { setBackgroundColor(surface) }
    private val title = label(context, 14f, palette.text, bold = true).apply { text = name }

    private val head = object : LinearLayout(context) {
        val swipe = SwipeAway(this, ways = { listOf("down") }, follow = false,
            reach = { (this@ExtensionSheet.height - top) / 3f },
            progress = { _, d -> slide(d.coerceAtLeast(0f)) },
            back = { slide(0f) },
            close = { _, _ -> host.close() })
        override fun onInterceptTouchEvent(e: MotionEvent) = swipe.onIntercept(e)
        override fun onTouchEvent(e: MotionEvent) = swipe.onTouch(e)
    }

    init {
        setOnClickListener { host.close() }
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        head.orientation = LinearLayout.VERTICAL
        head.background = GradientDrawable().apply {
            setColor(surface)
            cornerRadii = floatArrayOf(dpf(16), dpf(16), dpf(16), dpf(16), 0f, 0f, 0f, 0f)
            // No shadow: it would lie over the page too.
            setStroke(dp(1), palette.line)
        }
        head.addView(FrameLayout(context).apply {
            addView(View(context).apply { background = rounded(palette.line, dpf(2)) }, LayoutParams(dp(32), dp(4), Gravity.CENTER))
        }, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(20)))
        val row = LinearLayout(context).apply { gravity = Gravity.CENTER_VERTICAL; setPadding(dp(20), 0, dp(4), 0) }
        Favicons.of(icon)?.let {
            row.addView(ImageView(context).apply { setImageBitmap(it) }, LinearLayout.LayoutParams(dp(20), dp(20)).apply { marginEnd = dp(16) })
        }
        row.addView(title, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        row.addView(IconButton(context, "settings", "Settings for $name").apply {
            ink = palette.icon; press = palette.press
            setOnClickListener { host.details() }
        }, LinearLayout.LayoutParams(dp(48), dp(48)))
        head.addView(row, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48)))
        addView(cover, LayoutParams(LayoutParams.MATCH_PARENT, 0))
        addView(head, LayoutParams(LayoutParams.MATCH_PARENT, dp(HEAD), Gravity.BOTTOM))
    }

    /** The height the extension's page asks for, in px. */
    fun ask(height: Int) {
        asked = height
        requestLayout()
    }

    // The keyboard makes the window shorter, and so the sheet.
    override fun onMeasure(width: Int, height: Int) {
        val room = MeasureSpec.getSize(height) * 85 / 100 - dp(HEAD)
        val page = asked.coerceIn(minOf(dp(120), room), room)
        for (v in 0 until childCount) getChildAt(v).let {
            val at = it.layoutParams as LayoutParams
            if (it === head) at.bottomMargin = page else { at.height = page; at.gravity = Gravity.BOTTOM }
        }
        super.onMeasure(width, height)
    }

    override fun onLayout(changed: Boolean, left: Int, top: Int, right: Int, bottom: Int) {
        super.onLayout(changed, left, top, right, bottom)
        host.moved(head.translationY.toInt())
    }

    private fun slide(px: Float) {
        for (v in 0 until childCount) getChildAt(v).translationY = px
        host.moved(px.toInt())
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        cover.animate().alpha(0f).setStartDelay(150).setDuration(Motion.ms(context)).start()
        over = Over.of(this).also { it.opened(this, Over.ALL) { title } }
    }

    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        over?.closed(this)
    }

    private companion object {
        const val HEAD = 68
        // docs/design-system.md's own: a web shell's colours don't come to the window.
        const val LIGHT = """{"--text":"#0f1419","--icon":"#4a5567","--line":"#d5dbe3","--press":"rgba(15, 20, 25, 0.08)"}"""
        const val DARK = """{"--text":"#fafafa","--icon":"#bfbfbf","--line":"#3a3a3a","--press":"rgba(250, 250, 250, 0.12)"}"""
    }
}
