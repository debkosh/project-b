package dev.projectb.browser

import android.animation.Keyframe
import android.animation.ObjectAnimator
import android.animation.PropertyValuesHolder
import android.animation.ValueAnimator
import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.BitmapShader
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ColorFilter
import android.graphics.LinearGradient
import android.graphics.Matrix
import android.graphics.Paint
import android.graphics.PixelFormat
import android.graphics.Rect
import android.graphics.RectF
import android.graphics.Shader
import android.graphics.drawable.ClipDrawable
import android.graphics.drawable.Drawable
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.LayerDrawable
import android.graphics.drawable.StateListDrawable
import android.os.Build
import android.util.Base64
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.animation.LinearInterpolator
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.SeekBar
import android.widget.Switch
import org.json.JSONArray
import org.json.JSONObject
import java.util.concurrent.Executors
import kotlin.math.atan2
import kotlin.math.cbrt
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow
import kotlin.math.roundToInt
import kotlin.math.sin

/**
 * The picture behind the native Mobile shell's new tab (docs/wallpapers.md), as the web shells'
 * ui/background.js: Go draws it and sends it as an image, asked for when the choice, the scheme
 * or the size changes and every five minutes while the page shows. Hidden, nothing runs.
 * turned is called when a scene comes or goes, as the page lays itself out differently.
 */
class Background(private val page: ViewGroup, private val behind: Behind, private val card: () -> Rect?, private val send: (JSONObject) -> Unit, private val turned: () -> Unit) {
    /** The person's choice, Go's pref background. */
    var choice = JSONObject()
        set(v) { if (v.toString() != field.toString()) { field = v; draw(); behind.choice = v } }
    var dark = false
        set(v) { if (v != field) { field = v; draw(); behind.dark = v } }

    // What the panel has the page show while it is open, over the person's choice; which of the
    // sun and moon is up whatever the time; and whether it is a draft, at half the size.
    private var tried: JSONObject? = null
    private var show = ""
    private var draft = false
    private var whole = false

    private var visible = false
    private var asked = 0
    private var busy = false
    private var again = false
    private var shown = ""
    private val later = Runnable { draw() }
    private val choicesAsked = HashMap<Int, (JSONObject) -> Unit>()

    /** Whether a scene is behind the page. */
    val on get() = (tried ?: choice).optString("scene").isNotEmpty()

    fun visible(now: Boolean) {
        visible = now
        page.removeCallbacks(later)
        if (now) draw() else moves?.rest()
    }

    /** bars: a draft of the bars alone, as Blur and Tint are dragged, which change nothing here. */
    fun tryOut(next: JSONObject?, show: String = "", draft: Boolean = false, bars: Boolean = false) {
        behind.tryOut(next, draft || bars)
        val was = on
        tried = next
        this.show = show
        this.draft = draft
        draw()
        if (on != was) turned()
    }

    fun draw() {
        page.removeCallbacks(later)
        if (!on) {
            shown = ""
            still()
            return
        }
        if (busy) { again = true; return }
        val scale = if (draft) 0.5f else 1f
        // Without how the bars have it, which would only draw the same picture again.
        val c = JSONObject((tried ?: choice).toString()).apply { remove("blur"); remove("tint") }
        // With the scene behind the bars too, this is a part of the window's one picture.
        whole = Behind.wants(c)
        val of = if (whole) behind.root else page
        val w = (of.width * scale).roundToInt()
        val h = (of.height * scale).roundToInt()
        if (!visible || w == 0 || h == 0) return
        busy = true
        ask = JSONObject().put("w", w).put("h", h).put("dark", dark).put("show", show).put("choice", c)
        if (ask.toString() != moved) still()
        send(JSONObject().put("t", "background").put("id", ++asked).put("w", w).put("h", h)
            .put("dark", dark).put("show", show).put("choice", c))
    }

    /** Go's answer. The image is decoded off the main thread, the last one staying until then. */
    fun take(m: JSONObject) {
        if (m.optInt("id") != asked) return
        val src = m.optString("src")
        if (src.isEmpty() || src == shown && page.background is Part == whole) return done(null, shown)
        decoder.execute {
            val b = decode(src)
            page.post { done(b, src) }
        }
    }

    private fun done(b: Bitmap?, src: String) {
        busy = false
        if (b != null && on) {
            shown = src
            page.background = if (whole) Part(page, behind.root) { b } else Picture(b)
        }
        if (again) {
            again = false
            draw()
            return
        }
        move()
        if (visible && on) page.postDelayed(later, 5 * 60 * 1000L)
    }

    // What moves over the picture (Moves), and what it was asked for with: it plays once for each.
    private var moves: Moves? = null
    private var ask = JSONObject()
    private var moved = ""
    private var movesAsked = 0

    private fun still() {
        moves?.stop()
        moves = null
        moved = ""
    }

    private fun move() {
        val key = ask.toString()
        if (!on || !visible || key == moved) return
        still()
        moved = key
        val c = ask.getJSONObject("choice")
        // Animators are off where the system is asked to remove animations.
        if (!c.optBoolean("moving") || draft || !ValueAnimator.areAnimatorsEnabled()) return
        send(JSONObject(key).put("t", "backgroundMoves").put("id", ++movesAsked).put("from", Moves.times[c.optString("scene")] ?: 0.0))
    }

    /** Go's answer to that. */
    fun takeMoves(m: JSONObject) {
        val list = m.optJSONArray("moves") ?: return
        if (m.optInt("id") != movesAsked || moved.isEmpty() || !visible || list.length() == 0) return
        moves?.stop()
        moves = Moves(page, card(), ask.getJSONObject("choice").optString("scene"), list, m.optDouble("seconds", 12.0), if (whole) placeIn(page, behind.root) else Pair(0, 0))
    }

    /** A letter typed in the address: they rest. */
    fun typed() { moves?.rest() }

    /** What the panel offers for a choice, its thumbnails w × h pixels. */
    fun choices(choice: JSONObject, round: Int, w: Int, h: Int, then: (JSONObject) -> Unit) {
        val id = ++panelAsks
        choicesAsked.clear() // only the last ask's answer is drawn
        choicesAsked[id] = then
        send(JSONObject().put("t", "backgroundChoices").put("id", id).put("w", w).put("h", h)
            .put("dark", dark).put("round", round).put("choice", choice))
    }

    fun takeChoices(m: JSONObject) { choicesAsked.remove(m.optInt("id"))?.invoke(m) }

    /** Keeps a choice: Go's prefs message brings it back. */
    fun keep(next: JSONObject) = send(JSONObject().put("t", "setPref").put("name", "background").put("value", next.toString()))

    private var panelAsks = 0

    companion object {
        val decoder = Executors.newSingleThreadExecutor()

        fun decode(src: String): Bitmap? = try {
            val bytes = Base64.decode(src.substring(src.indexOf(',') + 1), Base64.DEFAULT)
            BitmapFactory.decodeByteArray(bytes, 0, bytes.size)
        } catch (e: IllegalArgumentException) { null }
    }
}

/**
 * What moves over the scene, as the web shells' ui/backgroundMoves.js: small see-through pictures
 * from Go, each a view of the page's overlay that slides, turns and fades for a few seconds, then
 * rests. Nothing else is drawn again, and they keep clear of the card. The next new tab goes on
 * from where they were.
 */
private class Moves(private val page: ViewGroup, card: Rect?, private val scene: String, list: JSONArray, private val seconds: Double, at: Pair<Int, Int>) {
    private class Piece(val view: View, val stay: Boolean, val run: ObjectAnimator)

    private val layer = object : FrameLayout(page.context) {
        override fun dispatchDraw(canvas: Canvas) {
            if (card != null) canvas.clipOutRect(card)
            super.dispatchDraw(canvas)
        }
    }
    private val from = times[scene] ?: 0.0
    private var over = false
    private val pieces: List<Piece>

    init {
        pieces = (0 until list.length()).mapNotNull { i ->
            val m = list.getJSONObject(i)
            val picture = Background.decode(m.optString("src")) ?: return@mapNotNull null
            val v = ImageView(page.context).apply { setImageBitmap(picture); scaleType = ImageView.ScaleType.FIT_XY }
            layer.addView(v, FrameLayout.LayoutParams(m.getDouble("wide").roundToInt().coerceAtLeast(1), m.getDouble("high").roundToInt().coerceAtLeast(1)))
            val frames = m.getJSONArray("frames")
            val holders = listOf(View.TRANSLATION_X, View.TRANSLATION_Y, View.ROTATION, View.SCALE_Y, View.ALPHA).mapIndexed { k, property ->
                val keys = (0 until frames.length()).map { f ->
                    val a = frames.getJSONArray(f)
                    // From where the page is in what they were made for.
                    val from = when (k) { 0 -> at.first; 1 -> at.second; else -> 0 }
                    Keyframe.ofFloat(a.getDouble(0).toFloat(), a.getDouble(k + 1).toFloat() - from)
                }
                PropertyValuesHolder.ofKeyframe(property, *keys.toTypedArray())
            }
            Piece(v, m.optBoolean("stay"), ObjectAnimator.ofPropertyValuesHolder(v, *holders.toTypedArray()).apply {
                duration = (seconds * 1000).toLong()
                interpolator = LinearInterpolator()
            })
        }
        // An overlay lays nothing out itself.
        layer.measure(View.MeasureSpec.makeMeasureSpec(page.width, View.MeasureSpec.EXACTLY), View.MeasureSpec.makeMeasureSpec(page.height, View.MeasureSpec.EXACTLY))
        layer.layout(0, 0, page.width, page.height)
        page.overlay.add(layer)
        // They lie on the still picture, not on what scrolls over it.
        page.setOnScrollChangeListener { _, _, _, _, _ -> stop() }
        for (p in pieces) p.run.start()
    }

    /** Stops them where they are: those that may stay do, the others fade. */
    fun rest() {
        if (over) return
        over = true
        val t = (pieces.firstOrNull()?.run?.currentPlayTime ?: 0L) / 1000.0
        times[scene] = from + own(min(t, seconds))
        for (p in pieces) {
            p.run.pause()
            if (!p.stay) p.view.animate().alpha(0f).setDuration(400)
        }
    }

    fun stop() {
        rest()
        page.setOnScrollChangeListener(null)
        for (p in pieces) {
            p.view.animate().cancel()
            p.run.cancel()
        }
        page.overlay.remove(layer)
    }

    // Over the last two seconds of a play the scene's own time slows to a stop, as sature's does.
    private fun own(t: Double) = t - max(0.0, t - (seconds - 2)).pow(2) / 4

    companion object {
        /** How long each scene has moved, by its id, so far. */
        val times = HashMap<String, Double>()
    }
}

/** A picture that covers its view, its middle showing when their shapes differ; radius rounds it. */
class Picture(private val bitmap: Bitmap, private val radius: Float = 0f) : Drawable() {
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG or Paint.FILTER_BITMAP_FLAG)
    private val shader = BitmapShader(bitmap, Shader.TileMode.CLAMP, Shader.TileMode.CLAMP)

    init { paint.shader = shader }

    override fun draw(canvas: Canvas) {
        val b = bounds
        val scale = max(b.width() / bitmap.width.toFloat(), b.height() / bitmap.height.toFloat())
        shader.setLocalMatrix(Matrix().apply {
            setScale(scale, scale)
            postTranslate(b.left + (b.width() - bitmap.width * scale) / 2, b.top + (b.height() - bitmap.height * scale) / 2)
        })
        canvas.drawRoundRect(RectF(b), radius, radius, paint)
    }

    override fun setAlpha(alpha: Int) { paint.alpha = alpha }
    override fun setColorFilter(f: ColorFilter?) { paint.colorFilter = f }
    @Deprecated("Deprecated in Java")
    override fun getOpacity() = if (radius == 0f) PixelFormat.OPAQUE else PixelFormat.TRANSLUCENT
}

/**
 * A switch's dot, in the middle of half its track. Not an InsetDrawable: Switch takes an inset for the
 * dot's shadow, so it stretched the dot over it and drew the track that much smaller.
 */
private class Dot(colour: Int, private val w: Int, private val h: Int, private val radius: Float) : Drawable() {
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = colour }

    override fun getIntrinsicWidth() = w
    override fun getIntrinsicHeight() = h
    override fun draw(canvas: Canvas) = canvas.drawCircle(bounds.exactCenterX(), bounds.exactCenterY(), radius, paint)
    override fun setAlpha(alpha: Int) { paint.alpha = alpha }
    override fun setColorFilter(f: ColorFilter?) {}
    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.TRANSLUCENT
}

/** Where a view is in root, as it is laid out: one that slides takes its picture with it. */
private fun placeIn(v: View, root: View): Pair<Int, Int> {
    var x = 0
    var y = 0
    var at: View? = v
    while (at != null && at !== root) {
        x += at.left
        y += at.top
        at = at.parent as? View
    }
    return Pair(x, y)
}

/** The part a view lies over of a picture that fills root, under a layer of a colour. */
class Part(private val view: View, private val root: View, private val layer: () -> Int = { Color.TRANSPARENT }, private val picture: () -> Bitmap?) : Drawable() {
    private val paint = Paint(Paint.FILTER_BITMAP_FLAG)

    override fun draw(canvas: Canvas) {
        val b = picture() ?: return
        val (x, y) = placeIn(view, root)
        val scale = max(root.width / b.width.toFloat(), root.height / b.height.toFloat())
        canvas.save()
        canvas.clipRect(bounds)
        canvas.drawBitmap(b, Matrix().apply {
            setScale(scale, scale)
            postTranslate((root.width - b.width * scale) / 2 - x, (root.height - b.height * scale) / 2 - y)
        }, paint)
        canvas.drawColor(layer())
        canvas.restore()
    }

    override fun setAlpha(alpha: Int) {}
    override fun setColorFilter(f: ColorFilter?) {}
    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.OPAQUE
}

/**
 * The scene behind the shell's bars, an option of the Background panel (docs/wallpapers.md), as the
 * web shells' ui/behind.js: one picture the size of root, blurred by Go and without its sun, moon
 * and stars, under a layer of the frame's colour. turned is called as it comes or goes, moved as
 * another picture takes its place.
 */
class Behind(val root: View, private val send: (JSONObject) -> Unit, private val turned: () -> Unit, private val moved: () -> Unit) {
    var choice = JSONObject()
        set(v) { field = v; draw() }
    var dark = false
        set(v) { field = v; draw() }
    private var tried: JSONObject? = null
    private var draft = false

    private var picture: Bitmap? = null
    private var layer = 1f
    private var foot = Color.TRANSPARENT
    private var asked = 0
    private var key = ""
    private var busy = false
    private var again = false
    private val painted = HashSet<View>()

    private val wanted get() = wants(tried ?: choice)
    /** Whether the bars have it: once the first picture is in. */
    val on get() = wanted && picture != null

    fun tryOut(next: JSONObject?, draft: Boolean) {
        tried = next?.let { JSONObject(it.toString()) }
        this.draft = draft
        draw()
    }

    fun draw() {
        if (!wanted) {
            key = ""
            if (picture != null) { picture = null; turned() }
            return
        }
        if (busy) { again = true; return }
        val scale = if (draft) 0.5f else 1f
        val w = (root.width * scale).roundToInt()
        val h = (root.height * scale).roundToInt()
        if (w == 0 || h == 0) return
        val ask = JSONObject().put("t", "background").put("w", w).put("h", h).put("dark", dark)
            .put("behind", (root.resources.displayMetrics.density * scale).toDouble()).put("choice", tried ?: choice)
        if (ask.toString() == key) return
        key = ask.toString()
        busy = true
        // Below 0: the new tab's own are above it.
        send(ask.put("id", --asked))
    }

    /** Go's answer. The last picture stays until this one is decoded. */
    fun take(m: JSONObject) {
        if (m.optInt("id") != asked || !busy) return
        Background.decoder.execute {
            val b = Background.decode(m.optString("src"))
            root.post {
                busy = false
                if (b != null && wanted) {
                    val was = on
                    picture = b
                    layer = m.optDouble("layer", 1.0).toFloat()
                    foot = Color.parseColor(m.optString("foot"))
                    if (was) { painted.forEach { it.invalidate() }; moved() } else turned()
                }
                if (again) { again = false; draw() }
            }
        }
    }

    /** The colour the bars have along the window's foot, for Android's navigation bar under them; "" while off. */
    fun footColour(palette: Palette): String {
        if (!on) return ""
        val f = palette["--frame"]
        val mix = { a: Int, b: Int -> (a * (1 - layer) + b * layer).roundToInt() }
        return String.format("#%02x%02x%02x", mix(Color.red(foot), Color.red(f)), mix(Color.green(foot), Color.green(f)), mix(Color.blue(foot), Color.blue(f)))
    }

    /** Paints a bar: its part of the scene, or the bar's own colour. */
    fun paint(bar: View, palette: Palette) {
        if (!on) {
            painted.remove(bar)
            return bar.setBackgroundColor(palette.bar)
        }
        painted.add(bar)
        bar.background = Part(bar, root, { Palette.alpha(palette["--frame"], layer) }) { picture }
    }

    companion object {
        fun wants(choice: JSONObject) = choice.optString("scene").isNotEmpty() && choice.optBoolean("behind")
    }
}

/** A colour's hue, in degrees, and strength in OKLCH, and the colour of an OKLCH: ui/hues.js. */
object Hues {
    fun of(hex: String): Pair<Double, Double> {
        val c = Color.parseColor(hex)
        val (r, g, b) = listOf(Color.red(c), Color.green(c), Color.blue(c)).map { v ->
            val x = v / 255.0
            if (x <= 0.04045) x / 12.92 else ((x + 0.055) / 1.055).pow(2.4)
        }
        val l = cbrt(0.4122214708 * r + 0.5363325363 * g + 0.0514459929 * b)
        val m = cbrt(0.2119034982 * r + 0.6806995451 * g + 0.1073969566 * b)
        val s = cbrt(0.0883024619 * r + 0.2817188376 * g + 0.6299787005 * b)
        val x = 1.9779984951 * l - 2.428592205 * m + 0.4505937099 * s
        val y = 0.0259040371 * l + 0.7827717662 * m - 0.808675766 * s
        return (Math.toDegrees(atan2(y, x)) + 360) % 360 to hypot(x, y)
    }

    fun hex(light: Double, strength: Double, hue: Double): String {
        var c = strength
        while (true) {
            val a = c * cos(Math.toRadians(hue))
            val b = c * sin(Math.toRadians(hue))
            val l = (light + 0.3963377774 * a + 0.2158037573 * b).pow(3)
            val m = (light - 0.1055613458 * a - 0.0638541728 * b).pow(3)
            val s = (light - 0.0894841775 * a - 1.291485548 * b).pow(3)
            val rgb = listOf(
                4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s,
                -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s,
                -0.0041960863 * l - 0.7034186147 * m + 1.707614701 * s,
            )
            if (c == 0.0 || rgb.all { it >= -1e-4 && it <= 1 + 1e-4 }) {
                return "#" + rgb.joinToString("") { v ->
                    val x = min(1.0, max(0.0, v))
                    val y = if (x <= 0.0031308) 12.92 * x else 1.055 * x.pow(1 / 2.4) - 0.055
                    (y * 255).roundToInt().toString(16).padStart(2, '0')
                }
            }
            c = max(0.0, c - 0.004)
        }
    }

    private val words = listOf(15 to "pink", 45 to "red", 75 to "orange", 110 to "yellow", 160 to "green", 210 to "teal", 280 to "blue", 325 to "purple", 361 to "pink")

    /** A hue as a word, for TalkBack. */
    fun word(hue: Double) = words.first { hue < it.first }.second
}

/**
 * The Background panel in a Sheet, as the web shells' ui/backgroundPanel.js: the scenes, a
 * colour for each part of the one chosen on one slider, the ready-made sets, and whether the sun
 * and moon follow the time. Everything shows on the page at once, and is kept when a slider is
 * let go.
 */
@SuppressLint("ViewConstructor", "UseSwitchCompatOrMaterialCode")
class BackgroundPanel(private val sheet: Sheet, private val palette: Palette, private val back: Background, close: () -> Unit) {
    private val context: Context = sheet.context
    private var choice = JSONObject(back.choice.toString())
    private var part = 0
    private var round = 0
    private var show = ""
    private var strength = 0.0
    private var scenes = listOf<JSONObject>()
    private var sets = listOf<JSONObject>()
    private var filling = false

    private val thumbs = row()
    private val thumbScroll = HorizontalScrollView(context).apply { isHorizontalScrollBarEnabled = false; addView(thumbs) }
    private val parts = row()
    private val hue = seek(360) { turn(it.toDouble()) }
    private val undo = IconButton(context, "undo", "Reset")
    private val hueRow = row()
    private val looks = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    private val setsRow = row()
    private val follow = Switch(context)
    private val time = seek(95) { choice.put("hour", it / 4.0); show = ""; back.tryOut(choice, show, true); words() }
    private val moon = seek(99) { choice.put("phase", it / 100.0); show = "phase"; back.tryOut(choice, show, true); words() }
    private val followRow: View
    private val moving = Switch(context)
    private val timeRow = labelled("Time", time)
    private val moonRow = labelled("Moon phase", moon)
    private val behind = Switch(context)
    private val blur = seek(100) { choice.put("blur", it / 100.0); back.tryOut(choice, show, bars = true); words() }
    private val tint = seek(100) { choice.put("tint", it / 100.0); back.tryOut(choice, show, bars = true); words() }
    // One undo for both.
    private val bothBack = IconButton(context, "undo", "Reset Blur and Tint")
    private val barsRow = row()
    private var centred = false

    init {
        val c = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
        val head = row()
        head.setPadding(head.dp(16), 0, head.dp(4), 0)
        head.addView(label(context, 15f, palette.text, bold = true).apply { text = "Background" }, LinearLayout.LayoutParams(0, WRAP, 1f))
        head.addView(IconButton(context, "close", "Close").apply { ink = palette.icon; press = palette.press; setOnClickListener { close() } }, square(48))
        // Over what scrolls, so on a short screen Close stays in reach.
        sheet.content.addView(head)
        thumbs.setPadding(thumbs.dp(12), thumbs.dp(4), thumbs.dp(12), thumbs.dp(4))
        c.addView(thumbScroll, LinearLayout.LayoutParams(MATCH, WRAP))
        parts.setPadding(parts.dp(8), parts.dp(8), parts.dp(8), 0)
        c.addView(parts, LinearLayout.LayoutParams(MATCH, WRAP))

        undo.ink = palette.icon
        undo.press = palette.press
        undo.setOnClickListener { colour(""); strength = 0.0; keep() }
        hue.keyProgressIncrement = 5
        hueRow.setPadding(hueRow.dp(4), 0, hueRow.dp(4), 0)
        hueRow.addView(hue, LinearLayout.LayoutParams(0, hueRow.dp(48), 1f))
        hueRow.addView(undo, square(48))
        c.addView(hueRow, LinearLayout.LayoutParams(MATCH, WRAP))

        setsRow.setPadding(setsRow.dp(16), setsRow.dp(8), setsRow.dp(4), setsRow.dp(8))
        setsRow.addView(looks, LinearLayout.LayoutParams(0, WRAP, 1f))
        setsRow.addView(IconButton(context, "shuffle", "Shuffle").apply {
            ink = palette.icon; press = palette.press
            setOnClickListener { round++; offer() }
        }, square(48))
        c.addView(setsRow, LinearLayout.LayoutParams(MATCH, WRAP))

        toggle(follow, "Sun and moon follow the time") { hold(!it) }
        followRow = follow
        c.addView(followRow, LinearLayout.LayoutParams(MATCH, WRAP))
        c.addView(timeRow, LinearLayout.LayoutParams(MATCH, WRAP))
        c.addView(moonRow, LinearLayout.LayoutParams(MATCH, WRAP))
        // Where the system removes animations nothing moves, and the row says why.
        moving.isEnabled = ValueAnimator.areAnimatorsEnabled()
        toggle(moving, "Movement") { choice.put("moving", it); keep() }
        c.addView(moving, LinearLayout.LayoutParams(MATCH, WRAP))
        toggle(behind, "Show behind the bars too") { choice.put("behind", it); keep() }
        c.addView(behind, LinearLayout.LayoutParams(MATCH, WRAP))
        barsRow.addView(LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            addView(labelled("Blur", blur), LinearLayout.LayoutParams(MATCH, WRAP))
            addView(labelled("Tint", tint), LinearLayout.LayoutParams(MATCH, WRAP))
        }, LinearLayout.LayoutParams(0, WRAP, 1f))
        bothBack.ink = palette.icon
        bothBack.press = palette.press
        bothBack.setOnClickListener { choice.put("blur", 0.5).put("tint", 0.5); keep() }
        barsRow.addView(bothBack, square(48))
        c.addView(barsRow, LinearLayout.LayoutParams(MATCH, WRAP))

        sheet.content.addView(ScrollView(context).apply { isVerticalScrollBarEnabled = false; addView(c) }, LinearLayout.LayoutParams(MATCH, WRAP))
        // The page shows whole behind it, not dimmed.
        sheet.setBackgroundColor(Color.TRANSPARENT)
        for (v in listOf(parts, hueRow, setsRow, followRow, timeRow, moonRow, moving, behind, barsRow)) v.visibility = View.GONE
        offer()
    }

    private fun row() = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL }
    private fun toggle(s: Switch, name: String, turned: (Boolean) -> Unit) {
        // The design system's switch, 36 by 20 with a 12 dot (design.css .switch), at half when it is off for good.
        fun drawn(shape: (Boolean) -> Drawable) = StateListDrawable().apply {
            for (on in listOf(true, false)) for (enabled in listOf(true, false)) {
                val state = { attr: Int, set: Boolean -> if (set) attr else -attr }
                addState(intArrayOf(state(android.R.attr.state_checked, on), state(android.R.attr.state_enabled, enabled)), shape(on).apply { alpha = if (enabled) 255 else 128 })
            }
        }
        s.trackDrawable = drawn { on ->
            rounded(if (on) palette.accentFill else Color.TRANSPARENT, s.dpf(10), if (on) palette.accentFill else palette.muted, s.dp(1)).apply { setSize(s.dp(36), s.dp(20)) }
        }
        s.thumbDrawable = drawn { on ->
            Dot(if (on) palette.onAccent else palette.muted, s.dp(18), s.dp(20), s.dpf(6))
        }
        s.switchMinWidth = s.dp(36)
        s.text = name
        s.setTextSize(android.util.TypedValue.COMPLEX_UNIT_DIP, 14f)
        s.setTextColor(palette.text)
        s.minHeight = s.dp(48)
        s.setPadding(s.dp(16), 0, s.dp(16), 0)
        s.setOnCheckedChangeListener { _, on -> if (!filling) turned(on) }
    }
    private fun square(size: Int) = LinearLayout.LayoutParams(sheet.dp(size), sheet.dp(size))

    private fun labelled(name: String, bar: SeekBar): View = row().apply {
        setPadding(dp(16), 0, dp(4), 0)
        addView(label(context, 14f, palette.text).apply { text = name }, LinearLayout.LayoutParams(dp(84), WRAP))
        addView(bar, LinearLayout.LayoutParams(0, dp(48), 1f))
        bar.contentDescription = name
        // Our own track: Android's fades the colour it is given, so the empty part hardly showed.
        val at = bar.progress
        bar.progressDrawable = LayerDrawable(arrayOf(
            rounded(palette.line, dpf(2)),
            ClipDrawable(rounded(palette.accentFill, dpf(2)), Gravity.START, ClipDrawable.HORIZONTAL),
        )).apply {
            setId(0, android.R.id.background)
            setId(1, android.R.id.progress)
            for (i in 0..1) { setLayerHeight(i, dp(4)); setLayerGravity(i, Gravity.CENTER_VERTICAL or Gravity.FILL_HORIZONTAL) }
        }
        bar.progress = at
        // The hairline shows a pale fill, amber's, on a white sheet.
        bar.thumb = GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setSize(dp(20), dp(20))
            setColor(palette.accentFill)
            setStroke(dp(1), palette.line)
        }
    }

    // A slider: moved follows it, and the choice is kept when it is let go, or at once when
    // TalkBack or a key moved it.
    private fun seek(top: Int, moved: (Int) -> Unit) = SeekBar(context).apply {
        max = top
        splitTrack = false
        setOnSeekBarChangeListener(object : SeekBar.OnSeekBarChangeListener {
            var held = false
            override fun onProgressChanged(b: SeekBar, v: Int, byPerson: Boolean) {
                if (!byPerson) return
                moved(v)
                if (!held) keep()
            }
            override fun onStartTrackingTouch(b: SeekBar) { held = true }
            override fun onStopTrackingTouch(b: SeekBar) { held = false; keep() }
        })
    }

    private fun scene() = scenes.firstOrNull { it.optString("id") == choice.optString("scene") }
    private fun partsOf(s: JSONObject) = s.getJSONArray("parts").let { a -> (0 until a.length()).map { a.getJSONObject(it) } }
    private fun look(): JSONObject? = choice.optJSONObject("looks")?.optJSONObject(choice.optString("scene"))
    private fun picked(i: Int): String = look()?.optJSONArray("colours")?.optString(i) ?: ""

    private fun offer() {
        back.choices(choice, round, sheet.dp(88), sheet.dp(66)) { m ->
            scenes = m.optJSONArray("scenes").objects()
            sets = m.optJSONArray("sets").objects()
            // Battery Saver turns animators off too, so it is asked first.
            moving.text = if (m.optBoolean("saving")) "Movement, resting to save battery" else if (moving.isEnabled) "Movement" else "Movement, off as your system removes animations"
            fill()
        }
    }

    private fun JSONArray?.objects() = (0 until (this?.length() ?: 0)).map { this!!.getJSONObject(it) }

    private fun keep() {
        back.tryOut(choice, show)
        back.keep(choice)
        offer()
    }

    private fun put(look: JSONObject) {
        val looks = choice.optJSONObject("looks") ?: JSONObject().also { choice.put("looks", it) }
        looks.put(choice.optString("scene"), look)
    }

    private fun colour(hex: String) {
        val n = partsOf(scene() ?: return).size
        val colours = (0 until n).map { if (it == part) hex else picked(it) }
        put(JSONObject().put("colours", JSONArray(colours)).put("strong", colours.any { it.isNotEmpty() } && look()?.optBoolean("strong") == true))
    }

    private fun tone(h: Double) = Color.parseColor(Hues.hex(if (back.dark) 0.62 else 0.78, strength, h))

    private fun turn(h: Double) {
        colour(Hues.hex(0.64, strength, h))
        back.tryOut(choice, show, true)
        paint(h)
        ((parts.getChildAt(part) as? ViewGroup)?.getChildAt(0)?.background as? GradientDrawable)?.setColor(tone(h))
    }

    // The slider in the part's strength, all the hues along it, its thumb in the hue it is at.
    private fun paint(h: Double) {
        hue.progressDrawable = Track(IntArray(13) { tone(it * 30.0) }, sheet.dpf(12))
        hue.thumb = GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setSize(sheet.dp(32), sheet.dp(32))
            setColor(tone(h))
            setStroke(sheet.dp(3), Color.WHITE)
        }
        say(hue, Hues.word(h))
    }

    private fun say(v: View, words: String) {
        if (Build.VERSION.SDK_INT >= 30) v.stateDescription = words.replaceFirstChar { it.uppercase() }
    }

    private fun hold(held: Boolean) {
        choice.put("held", held)
        if (held) {
            // Held, they start where they are now.
            val now = java.util.Calendar.getInstance()
            val hour = now.get(java.util.Calendar.HOUR_OF_DAY) + now.get(java.util.Calendar.MINUTE) / 60.0
            val months = (now.timeInMillis - 947182440000L) / (86400000 * 29.530588853)
            choice.put("hour", (hour * 4).toInt() / 4.0).put("phase", ((months % 1) * 100).toInt() / 100.0)
        }
        show = ""
        keep()
    }

    private fun words() {
        val at = java.util.Calendar.getInstance().apply {
            set(java.util.Calendar.HOUR_OF_DAY, 0)
            set(java.util.Calendar.MINUTE, (choice.optDouble("hour", 10.0) * 60).toInt())
        }
        say(time, android.text.format.DateFormat.getTimeFormat(context).format(at.time))
        say(moon, phases[(choice.optDouble("phase", 0.5) * 8).roundToInt() % 8])
        for ((bar, name) in listOf(blur to "blur", tint to "tint")) say(bar, "${(choice.optDouble(name, 0.5) * 100).roundToInt()}%")
        // Its room is kept: the sliders would shrink under the finger that first moves one.
        bothBack.isEnabled = blur.progress != 50 || tint.progress != 50
    }

    private fun ring(on: Boolean, radius: Float) = rounded(Color.TRANSPARENT, sheet.dpf(radius), if (on) palette.accent else palette.line, sheet.dp(if (on) 2 else 1))

    private fun fill() {
        val s = scene()
        filling = true
        val list = listOf(JSONObject().put("id", "").put("name", "Plain")) + scenes
        thumbs.removeAllViews()
        for (o in list) {
            val id = o.optString("id")
            val now = id == (s?.optString("id") ?: "")
            val t = FrameLayout(context).apply {
                setPadding(dp(4), dp(4), dp(4), dp(4))
                foreground = if (now) ring(true, 12f) else null
                isClickable = true
                isSelected = now
                setOnClickListener {
                    choice.put("scene", id)
                    part = 0
                    show = ""
                    strength = 0.0
                    keep()
                }
            }
            val face = if (id.isEmpty()) IconView(context, "none", palette.muted) else View(context)
            face.background = Background.decode(o.optString("thumb"))?.let { Picture(it, sheet.dpf(8)) }
            face.foreground = ring(false, 8f)
            t.addView(face, FrameLayout.LayoutParams(MATCH, MATCH))
            asButton(t, o.optString("name"))
            thumbs.addView(t, LinearLayout.LayoutParams(sheet.dp(96), sheet.dp(74)))
        }
        if (!centred) {
            centred = true
            val at = list.indexOfFirst { it.optString("id") == (s?.optString("id") ?: "") }
            thumbScroll.post { thumbScroll.scrollTo(max(0, sheet.dp(12 + 96 * at + 48) - thumbScroll.width / 2), 0) }
        }

        for (v in listOf(parts, hueRow, setsRow, behind)) v.visibility = if (s != null) View.VISIBLE else View.GONE
        val sky = s?.optBoolean("sky") == true
        followRow.visibility = if (sky) View.VISIBLE else View.GONE
        for (v in listOf(timeRow, moonRow)) v.visibility = if (sky && choice.optBoolean("held")) View.VISIBLE else View.GONE
        moving.visibility = if (s?.optBoolean("moves") == true) View.VISIBLE else View.GONE
        moving.isChecked = moving.isEnabled && choice.optBoolean("moving")
        behind.isChecked = choice.optBoolean("behind")
        barsRow.visibility = if (s != null && behind.isChecked) View.VISIBLE else View.GONE
        blur.progress = (choice.optDouble("blur", 0.5) * 100).roundToInt()
        tint.progress = (choice.optDouble("tint", 0.5) * 100).roundToInt()
        if (s != null) fillScene(s)
        filling = false
    }

    private fun fillScene(s: JSONObject) {
        val all = partsOf(s)
        parts.removeAllViews()
        for ((i, p) in all.withIndex()) {
            val name = p.optString("label")
            val b = LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER
                isClickable = true
                isSelected = i == part
                minimumHeight = dp(60)
                setOnClickListener {
                    part = i
                    strength = 0.0
                    show = when (name) { "Sun" -> "sun"; "Moon" -> "moon"; else -> "" }
                    back.tryOut(choice, show)
                    fill()
                }
            }
            b.addView(View(context).apply {
                background = GradientDrawable().apply { shape = GradientDrawable.OVAL; setColor(Palette.parseCss(p.optString("shown"))) }
                foreground = ring(i == part, 16f)
            }, square(32))
            b.addView(label(context, 14f, if (i == part) palette.text else palette.muted).apply { text = name },
                LinearLayout.LayoutParams(WRAP, WRAP).apply { topMargin = sheet.dp(4) })
            asButton(b, name)
            parts.addView(b, LinearLayout.LayoutParams(0, WRAP, 1f))
        }

        val name = all[part].optString("label")
        val (h, c) = Hues.of(picked(part).ifEmpty { all[part].optString("own") })
        if (strength == 0.0) strength = max(0.05, c)
        hue.contentDescription = "$name colour"
        hue.progress = h.roundToInt()
        paint(h)
        undo.isEnabled = picked(part).isNotEmpty()
        undo.contentDescription = "Reset $name"

        looks.removeAllViews()
        for ((k, three) in sets.chunked(3).withIndex()) {
            val line = row()
            for (o in three) {
                val colours = o.getJSONArray("colours")
                val strong = o.optBoolean("strong")
                val now = look()?.optJSONArray("colours")?.toString() == colours.toString() && look()?.optBoolean("strong") == strong
                val shown = o.getJSONArray("shown")
                val b = View(context).apply {
                    background = Stripes(IntArray(shown.length()) { Palette.parseCss(shown.getString(it)) }, dpf(8))
                    foreground = ring(now, 8f)
                    isClickable = true
                    isSelected = now
                    setOnClickListener {
                        put(JSONObject().put("colours", JSONArray(colours.toString())).put("strong", strong))
                        strength = 0.0
                        keep()
                    }
                }
                val words = listOf(0, 1).map { Hues.word(Hues.of(colours.getString(it)).first) }
                asButton(b, "${words[0].replaceFirstChar { it.uppercase() }} and ${words[1]}, ${if (strong) "strong" else "soft"}")
                line.addView(b, LinearLayout.LayoutParams(0, sheet.dp(34), 1f).apply { marginEnd = sheet.dp(8) })
            }
            looks.addView(line, LinearLayout.LayoutParams(MATCH, WRAP).apply { if (k > 0) topMargin = sheet.dp(8) })
        }

        follow.isChecked = !choice.optBoolean("held")
        time.progress = (choice.optDouble("hour", 10.0) * 4).roundToInt()
        moon.progress = (choice.optDouble("phase", 0.5) * 100).roundToInt()
        words()
    }

    private companion object {
        const val MATCH = ViewGroup.LayoutParams.MATCH_PARENT
        const val WRAP = ViewGroup.LayoutParams.WRAP_CONTENT
        val phases = listOf("New moon", "Waxing crescent", "First quarter", "Waxing gibbous", "Full moon", "Waning gibbous", "Last quarter", "Waning crescent")
    }
}

/** A slider's track of colours, half as high as its thumb, round at its ends. */
private class Track(private val colours: IntArray, private val half: Float) : Drawable() {
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG)

    override fun onBoundsChange(b: android.graphics.Rect) {
        paint.shader = LinearGradient(b.left.toFloat(), 0f, b.right.toFloat(), 0f, colours, null, Shader.TileMode.CLAMP)
    }

    override fun draw(canvas: Canvas) {
        val y = bounds.exactCenterY()
        canvas.drawRoundRect(bounds.left - half, y - half, bounds.right + half, y + half, half, half, paint)
    }

    override fun setAlpha(alpha: Int) { paint.alpha = alpha }
    override fun setColorFilter(f: ColorFilter?) { paint.colorFilter = f }
    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.TRANSLUCENT
}

/** A ready-made set: its colours side by side, equal in width. */
private class Stripes(private val colours: IntArray, private val radius: Float) : Drawable() {
    private val paint = Paint(Paint.ANTI_ALIAS_FLAG)

    override fun draw(canvas: Canvas) {
        val b = RectF(bounds)
        canvas.save()
        canvas.clipPath(android.graphics.Path().apply { addRoundRect(b, radius, radius, android.graphics.Path.Direction.CW) })
        val w = b.width() / colours.size
        for ((i, c) in colours.withIndex()) {
            paint.color = c
            canvas.drawRect(b.left + i * w, b.top, b.left + (i + 1) * w + 1, b.bottom, paint)
        }
        canvas.restore()
    }

    override fun setAlpha(alpha: Int) { paint.alpha = alpha }
    override fun setColorFilter(f: ColorFilter?) { paint.colorFilter = f }
    @Deprecated("Deprecated in Java")
    override fun getOpacity() = PixelFormat.TRANSLUCENT
}
