package dev.projectb.browser

import android.animation.ValueAnimator
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Typeface
import android.graphics.drawable.GradientDrawable
import android.net.Uri
import android.provider.Settings
import android.text.TextUtils
import android.util.Base64
import android.util.TypedValue
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.accessibility.AccessibilityManager
import android.view.accessibility.AccessibilityNodeInfo
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import org.json.JSONObject

// The native Mobile shell's building blocks, each the web Mobile shell's in size and colour
// (docs/shells.md, "The mobile shell"; the spec's section 7).

/** The design system's tokens, from one of Go's palettes (core/tones), by name. */
class Palette(json: JSONObject?, hueList: org.json.JSONArray? = null, dark: Boolean = false) {
    private val tokens = HashMap<String, Int>()

    /** The seven hues a workspace or group keeps, most distinct first: Go's tones.hues. */
    val hues = ArrayList<Hue>()

    class Hue(val color: String, val name: String)

    init {
        json?.keys()?.forEach { tokens[it] = parseCss(json.getString(it)) }
        for (i in 0 until (hueList?.length() ?: 0)) {
            val h = hueList!!.getJSONObject(i)
            val color = h.getInt("hue").toString()
            tokens["--hue-$color"] = parseCss(h.getString(if (dark) "dark" else "light"))
            hues.add(Hue(color, h.optString("name")))
        }
    }

    /** On a new tab's card over a scene: Go's tones for it (core/tones), as ui/background.css's. */
    fun onScene() = Palette(null).also { p ->
        p.tokens.putAll(tokens)
        p.hues.addAll(hues)
        p.tokens["--muted"] = this["--scene-muted"]
        p.tokens["--icon"] = this["--scene-icon"]
    }

    /** On a bar over the scene behind it: every word and icon in the text's colour (ui/background.css). */
    fun onBars() = Palette(null).also { p ->
        p.tokens.putAll(tokens)
        p.hues.addAll(hues)
        p.tokens["--muted"] = text
        p.tokens["--icon"] = text
    }

    operator fun get(name: String): Int = tokens[name] ?: Color.TRANSPARENT

    fun sameAs(other: Palette) = tokens == other.tokens

    /** A workspace's or group's colour: one of the hues, as Go drew it for this theme, or a picked #rrggbb as it is. */
    fun item(color: String): Int = if (color.isNotEmpty() && color.all { it.isDigit() }) this["--hue-$color"] else parseCss(color)

    val bar get() = this["--bar"]
    val surface get() = this["--surface"]
    val text get() = this["--text"]
    val muted get() = this["--muted"]
    val icon get() = this["--icon"]
    val line get() = this["--line"]
    val press get() = this["--press"]
    val accent get() = this["--accent"]
    val accentFill get() = this["--accent-fill"]
    val onAccent get() = this["--on-accent"]
    val accentSoft get() = this["--accent-soft"]
    val accentTint get() = this["--accent-tint"]
    val danger get() = this["--danger"]

    companion object {
        /** #rrggbb or rgba(r, g, b, a), as the tones are written. */
        fun parseCss(css: String): Int {
            if (css.startsWith("#")) return Color.parseColor(css)
            val m = Regex("""rgba\(\s*(\d+),\s*(\d+),\s*(\d+),\s*([\d.]+)\s*\)""").find(css) ?: return Color.TRANSPARENT
            val (r, g, b, a) = m.destructured
            return Color.argb((a.toFloat() * 255 + 0.5f).toInt(), r.toInt(), g.toInt(), b.toInt())
        }

        /** A colour at a fraction of its alpha, as color-mix(in srgb, c 70%, transparent). */
        fun alpha(c: Int, f: Float) = Color.argb((Color.alpha(c) * f).toInt(), Color.red(c), Color.green(c), Color.blue(c))
    }
}

fun View.dp(v: Number): Int = (v.toFloat() * resources.displayMetrics.density + 0.5f).toInt()

fun View.dpf(v: Number): Float = v.toFloat() * resources.displayMetrics.density

/** Whether motion is reduced, as prefers-reduced-motion says on the web: animations off. */
fun reducedMotion(context: Context): Boolean =
    Settings.Global.getFloat(context.contentResolver, Settings.Global.ANIMATOR_DURATION_SCALE, 1f) == 0f

/**
 * The design system's motion (docs/design-system.md, "Motion"; design.css's --motion and
 * --ease): every movement 100 ms on one curve that starts fast and settles, and none at all
 * with reduced motion.
 */
object Motion {
    fun ms(context: Context): Long = if (reducedMotion(context)) 0L else 100L
    val ease: android.view.animation.Interpolator = android.view.animation.PathInterpolator(0.2f, 0f, 0f, 1f)
}

/** A field's caret, its handles and what is selected in it, in the accent: Android's own are its theme's teal. */
fun EditText.inAccent(palette: Palette) {
    highlightColor = palette.accentSoft
    textCursorDrawable = textCursorDrawable?.mutate()?.apply { setTint(palette.accent) }
    textSelectHandle?.mutate()?.let { it.setTint(palette.accent); setTextSelectHandle(it) }
    textSelectHandleLeft?.mutate()?.let { it.setTint(palette.accent); setTextSelectHandleLeft(it) }
    textSelectHandleRight?.mutate()?.let { it.setTint(palette.accent); setTextSelectHandleRight(it) }
}

fun rounded(color: Int, radius: Float, stroke: Int = Color.TRANSPARENT, strokeWidth: Int = 0) =
    GradientDrawable().apply {
        setColor(color)
        cornerRadius = radius
        if (strokeWidth > 0) setStroke(strokeWidth, stroke)
    }

/** A text view in the design system's type: size in sp-as-dp, as the web's px. */
fun label(context: Context, size: Float, color: Int, bold: Boolean = false) = TextView(context).apply {
    setTextSize(TypedValue.COMPLEX_UNIT_DIP, size)
    setTextColor(color)
    if (bold) typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
    setSingleLine(true)
    ellipsize = TextUtils.TruncateAt.END
    includeFontPadding = false
}

/** Says a view is a button to a screen reader and the driver, named label. */
/**
 * Runs act on Enter in a field: on the keyboard's action (Done, Go, Search), which comes with
 * no key event, and on a key's Enter when it is let go. Both edges of a key's Enter are taken,
 * so a release whose press went elsewhere (the soft keyboard took it, as on Android 16) still
 * acts, and a single line's default, the focus moving on Enter's release, never runs
 * (docs/fragility.md, Enter in the native Rename field).
 */
fun onEnter(field: TextView, act: () -> Unit) {
    field.setOnEditorActionListener { _, _, e -> if (e == null) act(); true }
    field.setOnKeyListener { _, code, e ->
        if (code != KeyEvent.KEYCODE_ENTER && code != KeyEvent.KEYCODE_NUMPAD_ENTER) return@setOnKeyListener false
        if (e.action == KeyEvent.ACTION_UP) act()
        true
    }
}

/** The first thing in v that a press does something to, from the top. */
fun firstControl(v: View): View? = when {
    v.visibility != View.VISIBLE -> null
    v.isClickable -> v
    v is ViewGroup -> (0 until v.childCount).firstNotNullOfOrNull { firstControl(v.getChildAt(it)) }
    else -> null
}

fun asButton(v: View, name: String) {
    v.contentDescription = name
    v.accessibilityDelegate = object : View.AccessibilityDelegate() {
        override fun onInitializeAccessibilityNodeInfo(host: View, info: AccessibilityNodeInfo) {
            super.onInitializeAccessibilityNodeInfo(host, info)
            info.className = "android.widget.Button"
        }
    }
}

/**
 * A round icon button, 48dp to touch, its icon 20dp in the colour given, and a 40dp circle of
 * the press colour behind it while held, as the web shell's 40px buttons in a 48px target.
 */
open class IconButton(context: Context, var icon: String, name: String) : View(context) {
    var ink = Color.DKGRAY
        set(v) { field = v; invalidate() }
    var press = Color.TRANSPARENT
    var iconSize = 20f
    // The press circle's radius in dp: 20, a 40dp circle, or half the button where it is its
    // own circle, as the download bar's 44dp ones.
    var ring = 20f
    // A circle of plate behind the icon at all times, plateRing its radius in dp, and how far
    // towards the end, in dp, the icon and its circles sit off the button's middle.
    var plate = Color.TRANSPARENT
        set(v) { field = v; invalidate() }
    var plateRing = 20f
    var shift = 0f

    private val behind = Paint(Paint.ANTI_ALIAS_FLAG)

    init {
        isClickable = true
        asButton(this, name)
    }

    override fun onDraw(canvas: Canvas) {
        canvas.translate(dpf(shift), 0f)
        if (plate != Color.TRANSPARENT) {
            behind.color = plate
            canvas.drawCircle(width / 2f, height / 2f, dpf(plateRing), behind)
        }
        if (isPressed) {
            behind.color = press
            canvas.drawCircle(width / 2f, height / 2f, dpf(ring), behind)
        }
        val c = if (isEnabled) ink else Palette.alpha(ink, 0.38f)
        drawIcon(canvas, c)
    }

    open fun drawIcon(canvas: Canvas, color: Int) =
        Icons.draw(canvas, icon, color, dpf(iconSize), width / 2f, height / 2f)

    override fun drawableStateChanged() {
        super.drawableStateChanged()
        invalidate()
    }
}

/**
 * What a screen reader makes of the sheets and dialogs over a window: they are views in it, so
 * nothing tells TalkBack that one opened, and it stayed on the page behind, silent. While one is
 * up, all that isn't in the topmost can't be reached. As one opens, TalkBack goes to its title,
 * or says its name and goes to its first control where it draws none, and once the last closes,
 * back to where it was, or to what it finds where that is gone. The topmost is the one drawn on
 * top, as the web shells' (ui/top.js): one that opens under another waits until it is its turn.
 */
class Over private constructor() {
    private class Entry(val v: View, val above: Int, val title: () -> View?, val turn: () -> Unit) { var had = false }

    // Those up, the topmost last.
    private val up = ArrayList<Entry>()
    // What is out of reach, and what each was before.
    private val hid = LinkedHashMap<View, Int>()
    private var from: View? = null

    /**
     * v is up from now on, drawn as far up as above says, and title gives where in it the reader
     * goes. turn runs once, as v is first the topmost: at once, or when what lies over it closes.
     */
    fun opened(v: View, above: Int = 0, turn: () -> Unit = {}, title: () -> View?) {
        if (up.isEmpty() && from == null && reads(v)) from = focused(v.rootView)
        up.add(up.indexOfLast { it.above <= above } + 1, Entry(v, above, title, turn))
        reach()
        // Once it has slid in: a view still under the window's foot can't be gone to.
        heard(Motion.ms(v.context) + 100)
    }

    // The topmost has its turn, if it hasn't had it.
    private fun heard(after: Long) {
        val top = up.lastOrNull() ?: return
        if (top.had) return
        top.had = true
        top.turn()
        if (reads(top.v)) top.v.postDelayed({ if (up.lastOrNull() === top) top.title()?.let { go(it) } }, after)
    }

    /**
     * v is up in place of old, the same drawn again, as far up as old was: the reader goes to at,
     * and then old can go. Where old waited for its turn under another, v does.
     */
    fun replaced(old: View, v: View, at: View?, title: () -> View?, gone: () -> Unit) {
        val i = up.indexOfFirst { it.v === old }
        if (i >= 0) up[i] = Entry(v, up[i].above, title, up[i].turn).apply { had = up[i].had }
        v.post {
            if (up.lastOrNull()?.v === v) at?.let { go(it) }
            gone()
            reach()
        }
    }

    fun closed(v: View) {
        up.removeAll { it.v === v }
        reach()
        Wait.again()
        // In a moment, as another sheet often opens in this one's place.
        v.rootView.post {
            heard(0)
            if (up.isEmpty()) {
                from?.let { if (it.isAttachedToWindow && it.isShown) go(it) }
                from = null
            }
        }
    }

    private fun reach() {
        for ((v, was) in hid) v.importantForAccessibility = was
        hid.clear()
        var at = up.lastOrNull()?.v ?: return
        while (true) {
            val parent = at.parent as? ViewGroup ?: return
            for (i in 0 until parent.childCount) {
                val beside = parent.getChildAt(i)
                if (beside === at) continue
                hid[beside] = beside.importantForAccessibility
                beside.importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
            }
            at = parent
        }
    }

    private fun reads(v: View) = v.context.getSystemService(AccessibilityManager::class.java).isTouchExplorationEnabled

    private fun go(v: View) = v.performAccessibilityAction(AccessibilityNodeInfo.ACTION_ACCESSIBILITY_FOCUS, null)

    companion object {
        /** A page's dialog, or a computer's request, over every sheet; and the shell's own question, over that. */
        const val SHEETS = 1
        const val ALL = 2

        private val windows = java.util.WeakHashMap<View, Over>()

        /** The window's that v is in. */
        fun of(v: View): Over = windows.getOrPut(v.rootView) { Over() }

        /** What a screen reader is on, in v or v itself, or null. */
        fun focused(v: View): View? = when {
            v.isAccessibilityFocused -> v
            v is ViewGroup -> (0 until v.childCount).firstNotNullOfOrNull { focused(v.getChildAt(it)) }
            else -> null
        }

        /** A dialog's title and what it says, as one to hear. */
        fun words(title: String, line: String): String = if (line.isEmpty()) title else title.trimEnd('.') + ". " + line

        /** v takes presses only to keep them from what is behind: no button to a reader, but a kind of its own when given. */
        fun plain(v: View, kind: String? = null) {
            v.accessibilityDelegate = object : View.AccessibilityDelegate() {
                override fun onInitializeAccessibilityNodeInfo(host: View, info: AccessibilityNodeInfo) {
                    super.onInitializeAccessibilityNodeInfo(host, info)
                    if (kind != null) info.className = kind
                    info.isClickable = false
                    info.removeAction(AccessibilityNodeInfo.AccessibilityAction.ACTION_CLICK)
                }
            }
        }
    }
}

/**
 * A bottom sheet over the window: the backdrop, the bar's colour at 70%, a tap on which closes
 * it, and the panel, the surface with a 16dp top radius and a 32 by 4 handle, which slides up in
 * 200ms and which a swipe down on the handle closes. As the web shell's Sheet.svelte.
 */
class Sheet(context: Context, name: String, palette: Palette, private val onClose: () -> Unit) : FrameLayout(context) {
    // A question over the sheet (Confirm): it goes with the sheet, which is Cancel.
    fun ask(confirm: View) = addView(confirm, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))

    /** A sheet that asks something takes no press in its first half second, once it has slid up (Wait). */
    var wait: Wait? = null

    override fun dispatchTouchEvent(e: MotionEvent) = wait?.touch(e) == true || super.dispatchTouchEvent(e)
    override fun dispatchKeyEvent(e: KeyEvent) = wait?.key(e) == true || super.dispatchKeyEvent(e)
    override fun onWindowFocusChanged(on: Boolean) {
        super.onWindowFocusChanged(on)
        wait?.windowFocus(on)
    }

    val content = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    // Never the whole window: 24dp stay above it, and what doesn't fit scrolls under the handle.
    private val panel = object : LinearLayout(context) {
        override fun onMeasure(w: Int, h: Int) = super.onMeasure(w, MeasureSpec.makeMeasureSpec(MeasureSpec.getSize(h) - dp(24), MeasureSpec.AT_MOST))
    }.apply { orientation = LinearLayout.VERTICAL }
    private val scroll = ScrollView(context).apply { isFocusable = false; addView(content) }

    /** Back to its first row, for a list that takes the place of what it held. */
    fun toTop() = scroll.scrollTo(0, 0)

    /** Room left under it, for the bars at the foot to stay in view. */
    fun over(room: Int) {
        panel.layoutParams = (panel.layoutParams as LayoutParams).apply { bottomMargin = room }
    }

    /** What draws the sheet's title, where one does: a screen reader goes to it, not told the name. */
    var title: View? = null
    private val sheetName = name
    /** How far up it is drawn, among what is open (Over). */
    var above = 0
    private var over: Over? = null
    // The same sheet in the colours before, which this one takes the place of.
    private var before: Sheet? = null
    /** Holds what drawing it again would lose: a name being typed, or a question or a menu over its panel. */
    val busy get() = findFocus() is EditText || childCount > 1

    init {
        setBackgroundColor(Palette.alpha(palette.bar, 0.7f))
        // The way out by the backdrop waits too, as a screen reader's press on it is a press like another.
        setOnClickListener { if (wait?.early() != true) onClose() }
        contentDescription = name
        // The backdrop is no button to a screen reader, which has the back gesture.
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        panel.background = GradientDrawable().apply {
            setColor(palette.surface)
            cornerRadii = floatArrayOf(dpf(16), dpf(16), dpf(16), dpf(16), 0f, 0f, 0f, 0f)
        }
        panel.elevation = dpf(8)
        panel.isClickable = true
        Over.plain(panel)
        panel.setPadding(0, 0, 0, dp(8))
        // A swipe down on the handle shows how far it has gone (docs/ux-guide.md, "Swipes and
        // drags"; the web shell's Sheet.svelte): the panel follows the finger down, and upward it
        // resists, a fifth as fast. Past a third of its height it is armed, the dim behind it at
        // half; let go then, or flung, it slides down from where it is and closes; short, it
        // eases back up.
        val handle = object : FrameLayout(context) {
            val gesture = SwipeAway(
                this,
                ways = { listOf("down", "up") },
                close = { way, _ -> if (way == "up") settle() else leave() },
                follow = false,
                reach = { if (it == "down") panel.height / 3f else Float.MAX_VALUE },
                progress = { way, d ->
                    val y = if (way == "up") -d else d
                    panel.translationY = if (y > 0) y else y / 5
                },
                armed = { _, on -> dim(if (on) 128 else 255, 100) },
                back = { settle() },
            )

            override fun onTouchEvent(e: MotionEvent) = gesture.onTouch(e)
        }
        handle.addView(View(context).apply { background = rounded(palette.line, dpf(2)) },
            LayoutParams(dp(32), dp(4), Gravity.CENTER))
        panel.addView(handle, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(20)))
        panel.addView(scroll, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        addView(panel, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.BOTTOM))
    }

    // The dim behind the panel, to alpha over ms.
    private fun dim(to: Int, ms: Long) {
        val from = background.alpha
        ValueAnimator.ofInt(from, to).apply {
            duration = ms
            addUpdateListener { background.alpha = it.animatedValue as Int }
            start()
        }
    }

    private fun settle() {
        val ms = Motion.ms(context)
        dim(255, ms)
        panel.animate().translationY(0f).setDuration(ms).setInterpolator(Motion.ease).start()
    }

    private fun leave() {
        val ms = Motion.ms(context)
        if (ms == 0L) return onClose()
        dim(0, ms)
        panel.animate().translationY(panel.height.toFloat()).setDuration(ms).setInterpolator(Motion.ease).withEndAction { onClose() }.start()
    }

    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        over?.closed(this)
        over = null
    }

    /**
     * This is old drawn again, and is added over it: it doesn't slide up a second time, nor is
     * it said again. A screen reader goes to where it was in old, and then old goes.
     */
    fun replaces(old: Sheet) {
        before = old
        old.background = null
    }

    // Where in it a screen reader is, as child numbers from the sheet down, or null when it isn't in it.
    private fun place(): List<Int>? {
        var v = Over.focused(this) ?: return null
        val way = ArrayList<Int>()
        while (v !== this) {
            val parent = v.parent as ViewGroup
            way.add(0, parent.indexOfChild(v))
            v = parent
        }
        return way
    }

    private fun at(place: List<Int>): View? = place.fold<Int, View?>(this) { v, i -> (v as? ViewGroup)?.getChildAt(i) }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        over = Over.of(this)
        val old = before
        // A question drawn again waits again: it is new under the finger.
        wait?.start(if (old != null) Wait.REDRAWN else Wait.MS)
        if (old != null) {
            before = null
            val was = old.place()?.let(::at)
            over?.replaced(old, this, was, { title ?: firstControl(content) }) { (old.parent as? ViewGroup)?.removeView(old) }
            return
        }
        if (title == null) panel.accessibilityPaneTitle = sheetName
        over?.opened(this, above) { title ?: firstControl(content) }
        if (Motion.ms(context) == 0L) return
        panel.translationY = 10000f
        panel.post {
            ValueAnimator.ofFloat(panel.height.toFloat(), 0f).apply {
                duration = Motion.ms(context)
                interpolator = Motion.ease
                addUpdateListener {
                    panel.translationY = it.animatedValue as Float
                    // The half second runs from when it has come to rest.
                    if (it.animatedFraction == 1f) wait?.start()
                }
                start()
            }
        }
    }
}

/** A 48dp row of a sheet: an icon, its name, with a line under it when given, and a chevron or a tick at its end. */
fun sheetRow(context: Context, palette: Palette, icon: String?, name: String, end: String? = null,
             nameColor: Int = palette.text, enabled: Boolean = true, note: String? = null, under: String? = null, onClick: () -> Unit): View {
    val row = LinearLayout(context)
    row.orientation = LinearLayout.HORIZONTAL
    row.gravity = Gravity.CENTER_VERTICAL
    row.setPadding(row.dp(16), 0, row.dp(12), 0)
    row.background = android.graphics.drawable.StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_pressed), android.graphics.drawable.ColorDrawable(palette.press))
    }
    row.isClickable = enabled
    row.isEnabled = enabled
    row.setOnClickListener { if (enabled) onClick() }
    asButton(row, if (under != null) "$name, $under" else name)
    // Disabled, as the web shell's: dimmed, and pressing it does nothing.
    val fade = { c: Int -> if (enabled) c else Palette.alpha(c, 0.38f) }
    if (icon != null) {
        row.addView(IconView(context, icon, fade(palette.icon)), LinearLayout.LayoutParams(row.dp(24), row.dp(24)).apply { marginEnd = row.dp(16) })
    }
    val words = label(context, 14f, fade(nameColor)).apply { text = name }
    val room = LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f)
    if (under == null) row.addView(words, room)
    else row.addView(LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        addView(words)
        // A long line is cut in its middle, so its start and how it ends both show.
        addView(label(context, 12f, palette.muted).apply { text = under; ellipsize = TextUtils.TruncateAt.MIDDLE },
            LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { topMargin = row.dp(2) })
    }, room)
    if (note != null) row.addView(label(context, 12f, palette.muted).apply { text = note },
        LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { marginEnd = row.dp(8) })
    if (end != null) row.addView(IconView(context, end, fade(palette.icon)), LinearLayout.LayoutParams(row.dp(24), row.dp(24)))
    row.minimumHeight = row.dp(48)
    return row
}

/** An icon alone, drawn at 20dp in its box, or the size given, filled for a star that is on. */
class IconView(context: Context, icon: String, color: Int, private val size: Float = 20f, filled: Boolean = false) : View(context) {
    var icon = icon
        set(v) { field = v; invalidate() }
    var color = color
        set(v) { field = v; invalidate() }
    var filled = filled
        set(v) { field = v; invalidate() }

    override fun onDraw(canvas: Canvas) {
        if (icon.isNotEmpty()) Icons.draw(canvas, icon, color, dpf(size), width / 2f, height / 2f, filled)
    }
}

/**
 * A tab's favicon, or the first letter of its label on the accent's soft fill while it has none,
 * as the web shell's Favicon.svelte.
 */
class FaviconView(context: Context, private val palette: Palette, private val sizeDp: Float, private val onBar: Boolean = false) : View(context) {
    private var bitmap: Bitmap? = null
    private var letter = ""
    private var host = ""
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG)
    private var sound = ""

    /** The colour behind the tab's sound badge, as the web shells' SoundBadge, or none: a
     * picture on the icon's corner, 6dp past it, so what holds the icon mustn't clip it. */
    var badge: Int? = null

    fun set(tab: JSONObject) {
        sound = soundOf(tab)
        bitmap = Favicons.of(tab.optString("favicon"))
        host = hostOf(tab.optString("url")).lowercase()
        // The site's letter, as the web shells' tiles: not the title's, which is the same
        // letter for every tab of one site. A tab with no site takes its label's.
        letter = (host.ifEmpty { tabLabel(tab) }).take(1).uppercase()
        SiteTiles.watch(this)
        invalidate()
    }

    override fun onDraw(canvas: Canvas) {
        drawSite(canvas)
        val behind = badge ?: return
        if (sound.isEmpty()) return
        val right = (width + dpf(sizeDp)) / 2 + dpf(6)
        val bottom = (height + dpf(sizeDp)) / 2 + dpf(5)
        paint.color = behind
        canvas.drawRoundRect(right - dpf(13), bottom - dpf(13), right, bottom, dpf(4), dpf(4), paint)
        Icons.draw(canvas, sound, palette.text, dpf(12), right - dpf(6.5f), bottom - dpf(6.5f), weight = 2.7f)
    }

    private fun drawSite(canvas: Canvas) {
        val s = dpf(sizeDp)
        val l = (width - s) / 2
        val t = (height - s) / 2
        val b = bitmap
        if (b != null) {
            canvas.drawBitmap(b, null, android.graphics.RectF(l, t, l + s, t + s), paint)
            return
        }
        // A site's letter tile, in the colours the web shells give it (SiteTiles); the accent's
        // soft tint until they come, and for a tab with no site.
        val tile = if (host.isEmpty()) null else SiteTiles.of(host)?.optJSONObject(if (onBar) "bar" else if (sizeDp < 32f) "surface" else "surfaceLarge")
        val r = if (tile != null) s * 0.28f else dpf(4)
        paint.style = Paint.Style.FILL
        paint.color = tile?.let { Palette.parseCss(it.optString("background")) } ?: palette.accentSoft
        canvas.drawRoundRect(l, t, l + s, t + s, r, r, paint)
        if (tile != null) {
            paint.style = Paint.Style.STROKE
            paint.strokeWidth = dpf(1)
            paint.color = Palette.parseCss(tile.optString("border"))
            canvas.drawRoundRect(l + dpf(0.5f), t + dpf(0.5f), l + s - dpf(0.5f), t + s - dpf(0.5f), r, r, paint)
            paint.style = Paint.Style.FILL
        }
        paint.color = tile?.let { Palette.parseCss(it.optString("letter")) } ?: palette.text
        paint.textAlign = Paint.Align.CENTER
        paint.textSize = s * 0.6f
        paint.typeface = Typeface.DEFAULT_BOLD
        canvas.drawText(letter, width / 2f, height / 2f - (paint.descent() + paint.ascent()) / 2, paint)
    }
}

/**
 * Sites' letter tiles, as the web shells' tint.js makes them: Go makes them from the same
 * gulal (tones.SiteTilesOf), for light or dark, so a site is the same
 * colour in both phone shells and on the desktop. A host not yet here is asked for, a batch
 * at a time, and the tiles drawing it are drawn again when its colours come.
 */
object SiteTiles {
    private val tiles = HashMap<String, JSONObject>()
    private val asked = HashSet<String>()
    private val waiting = LinkedHashSet<String>()
    private val views = java.util.WeakHashMap<View, Boolean>()
    private val main = android.os.Handler(android.os.Looper.getMainLooper())
    /** Sends Go a siteTiles ask for hosts, in the palette's scheme. */
    var ask: ((List<String>, Boolean) -> Unit)? = null
    private var dark: Boolean? = null

    /** Whether the tiles are for dark: a change forgets the other's tiles. */
    fun use(isDark: Boolean) {
        if (isDark == dark) return
        dark = isDark
        tiles.clear()
        asked.clear()
        for (v in views.keys.toList()) v.invalidate()
    }

    fun watch(v: View) { views[v] = true }

    fun of(host: String): JSONObject? {
        tiles[host]?.let { return it }
        if (asked.add(host)) {
            if (waiting.isEmpty()) main.post {
                val hosts = waiting.toList()
                waiting.clear()
                if (hosts.isNotEmpty()) ask?.invoke(hosts, dark == true)
            }
            waiting.add(host)
        }
        return null
    }

    /** Go's answer: the tiles, kept if they are for the scheme in use. */
    fun take(m: JSONObject) {
        if (m.optBoolean("dark") != dark) return
        val got = m.optJSONObject("tiles") ?: return
        for (h in got.keys()) tiles[h] = got.getJSONObject(h)
        for (v in views.keys.toList()) v.invalidate()
    }
}

/** Favicons from the data URLs Go sends, decoded once each. */
object Favicons {
    private val cache = object : android.util.LruCache<String, Bitmap>(64) {}

    fun of(url: String): Bitmap? {
        if (!url.startsWith("data:")) return null
        cache.get(url)?.let { return it }
        val comma = url.indexOf(',')
        if (comma < 0 || !url.substring(0, comma).endsWith(";base64")) return null
        val bytes = try { Base64.decode(url.substring(comma + 1), Base64.DEFAULT) } catch (e: IllegalArgumentException) { return null }
        val b = BitmapFactory.decodeByteArray(bytes, 0, bytes.size) ?: return null
        cache.put(url, b)
        return b
    }
}

/** What a tab's sound mark says, as the SDK's soundOf: "muted" while the tab is muted, playing
 * or not, "sound" while its page plays, "" for no mark. */
fun soundOf(tab: JSONObject): String = if (tab.optBoolean("muted")) "muted" else if (tab.optBoolean("audible")) "sound" else ""

/** A tab shown by its icon with a sound badge, to a screen reader: its name, then its sound. */
fun withSound(name: String, tab: JSONObject): String = when (soundOf(tab)) {
    "muted" -> "$name, muted"
    "sound" -> "$name, playing sound"
    else -> name
}

/** A tab's sound mark, a button that mutes it or unmutes it (docs/popout-video.md). On a card,
 * a 32dp disc of the surface in its 48dp, raised a little over the picture; in a row, the icon alone. */
class SoundButton(context: Context, palette: Palette, tab: JSONObject, private val raised: Boolean, onPress: () -> Unit) :
    IconButton(context, soundOf(tab), (if (tab.optBoolean("muted")) "Unmute " else "Mute ") + tabLabel(tab)) {
    private val disc = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        color = palette.surface
        setShadowLayer(dpf(4), 0f, dpf(1), Palette.alpha(Color.BLACK, 0.35f))
    }

    init {
        ink = if (raised) palette.text else palette.icon
        press = palette.press
        iconSize = 18f
        if (raised) ring = 16f
        setOnClickListener { onPress() }
    }

    override fun onDraw(canvas: Canvas) {
        if (raised) canvas.drawCircle(width / 2f, height / 2f, dpf(16), disc)
        super.onDraw(canvas)
    }
}

/** What a tab is called: the name the person gave it, else its title, else its address's host, else New Tab, as the SDK's tabLabel. */
fun tabLabel(tab: JSONObject): String {
    val title = tab.optString("name").ifEmpty { tab.optString("title") }
    if (title.isNotEmpty()) return title
    val url = tab.optString("url")
    if (url.isNotEmpty()) return siteOf(url) ?: url
    return "New Tab"
}

/** A site as a row or tile names it: its host by its name (SiteNames), with its port if it has
 * one, as the web shells' hostName: two local servers on different ports are different sites. */
fun siteOf(url: String): String? {
    val u = Uri.parse(url)
    val host = u.host?.takeIf { it.isNotEmpty() } ?: return null
    return SiteNames.name(host) + if (u.port != -1) ":${u.port}" else ""
}

/** A tab's address as the switcher's cards show it: its site (siteOf), without www. */
fun hostOf(url: String): String {
    if (url.isEmpty()) return ""
    return siteOf(url)?.removePrefix("www.") ?: url
}

/**
 * The names sites show by (docs/ux-guide.md, "Site names"), as shell/src/names.js keeps them
 * for the web shells. A host in other letters is in an address in its xn-- form; the engine
 * decides whether it shows in its own letters, with Chromium's spoof check, and Go adds its
 * answers to each message holding one, as "names": each such host to its name. The shell
 * never decodes a name itself: a host not here shows as the address has it.
 */
object SiteNames {
    private val names = HashMap<String, String>()

    /** Keeps a message's names, before it is handled. */
    fun learn(m: JSONObject) {
        val n = m.optJSONObject("names") ?: return
        for (host in n.keys()) names[host] = n.optString(host)
    }

    /** The name a host shows by. */
    fun name(host: String): String = names[host.lowercase()] ?: host

    /** An address as a field or a list shows it whole: its host by its name, the rest as it is. */
    fun shown(url: String): String {
        val host = Uri.parse(url).host ?: return url
        val name = names[host.lowercase()] ?: return url
        val at = url.indexOf("://")
        if (at < 0) return url
        val i = url.lowercase().indexOf(host.lowercase(), at + 3)
        return if (i < 0) url else url.substring(0, i) + name + url.substring(i + host.length)
    }

    /**
     * What an address bar shows of a site's address at rest (docs/ux-guide.md, "The address at
     * rest"), as names.js's shownParts: the scheme when it isn't https, the host by its name
     * with its port, and the path, query and fragment as the address has them, none for a bare
     * "/". A user or password before the host never shows. siteOnly shows the host alone. Null
     * for an address that isn't a site's.
     */
    fun parts(url: String, siteOnly: Boolean): Parts? {
        val u = Uri.parse(url)
        if ((u.scheme != "http" && u.scheme != "https") || u.host.isNullOrEmpty()) return null
        val host = siteOf(url) ?: return null
        if (siteOnly) return Parts("", host, "")
        val from = url.indexOf("//") + 2
        val at = url.substring(from).indexOfFirst { it == '/' || it == '?' || it == '#' }
        val rest = if (at < 0) "" else url.substring(from + at)
        return Parts(if (u.scheme == "http") "http://" else "", host, if (rest == "/") "" else rest)
    }

    data class Parts(val lead: String, val host: String, val rest: String)

    /** The address a field's text stands for: address itself while the text is still how it shows. */
    fun addressOf(text: String, address: String): String =
        if (address.isNotEmpty() && text == shown(address)) address else text
}
