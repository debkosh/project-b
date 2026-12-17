package dev.projectb.browser

import android.annotation.SuppressLint
import android.content.Context
import android.content.res.Configuration
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.drawable.GradientDrawable
import android.graphics.drawable.InsetDrawable
import android.graphics.drawable.StateListDrawable
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.widget.FrameLayout
import android.widget.LinearLayout
import org.json.JSONObject

/**
 * What the QR scanner draws over its camera (docs/passkeys.md, The scanner): the frame to aim
 * with, ✕ and the torch on top, and at the foot the panel that says what the code read holds,
 * with one big button that does it. ScanActivity has the camera, and Go the words.
 */
@SuppressLint("ViewConstructor")
class ScanView(context: Context, look: String, private val on: Actions) : FrameLayout(context) {
    interface Actions {
        fun close()
        fun torch(on: Boolean)

        /** A press on the panel's button, or the small one under it: what it does. */
        fun act(action: String)

        /** The person swiped the panel away. */
        fun dismissed()
    }

    private val palette: Palette

    /** Whether the panel is dark, and so what stands behind the system's buttons with it up. */
    val dark: Boolean
    private val line = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE; color = Color.WHITE }
    private val dim = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Palette.alpha(Color.BLACK, 0.55f) }
    private val around = Path().apply { fillType = Path.FillType.EVEN_ODD }
    private val foot: LinearLayout
    private val content = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    private val top = FrameLayout(context)
    private var lit = false
    private var shows = false

    init {
        val given = JSONObject(look)
        val theme = given.optString("theme")
        dark = theme == "dark" || theme == "system" &&
            (resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES
        palette = Palette(given.optJSONObject("tones")?.optJSONObject(if (dark) "dark" else "light"))
        setWillNotDraw(false)
        line.strokeWidth = dpf(2)

        fun button(icon: String, name: String, run: (IconButton) -> Unit) = IconButton(context, icon, name).apply {
            ink = Color.WHITE
            press = Palette.alpha(Color.WHITE, 0.2f)
            iconSize = 24f
            background = chip()
            setOnClickListener { run(this) }
        }
        top.addView(button("stop", "Close") { on.close() }, LayoutParams(dp(48), dp(48), Gravity.START))
        if (context.packageManager.hasSystemFeature(android.content.pm.PackageManager.FEATURE_CAMERA_FLASH)) {
            top.addView(button("torch", "Turn on the torch") {
                lit = !lit
                it.contentDescription = if (lit) "Turn off the torch" else "Turn on the torch"
                it.icon = if (lit) "torchOn" else "torch"
                it.invalidate()
                on.torch(lit)
            }, LayoutParams(dp(48), dp(48), Gravity.END))
        }
        addView(top, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.TOP))

        // The panel: swiped down, it goes, and the code it was about stays read.
        foot = object : LinearLayout(context) {
            val away = SwipeAway(this, { if (shows) listOf("down") else emptyList() }, { _, _ -> clear(); on.dismissed() })
            override fun onInterceptTouchEvent(e: MotionEvent) = away.onIntercept(e)

            @SuppressLint("ClickableViewAccessibility")
            override fun onTouchEvent(e: MotionEvent) = away.onTouch(e)
        }.apply {
            orientation = LinearLayout.VERTICAL
            accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
            // A hairline at its top: in dark it is near the camera's own colour. The other
            // three sides' lie outside the screen.
            background = GradientDrawable().apply {
                setColor(palette.surface)
                setStroke(dp(1), palette.line)
                cornerRadii = floatArrayOf(dpf(16), dpf(16), dpf(16), dpf(16), 0f, 0f, 0f, 0f)
            }
            addView(content, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT))
        }
        // As wide as a phone held upright, on anything wider.
        val width = if (resources.configuration.screenWidthDp > 600) dp(560) else LayoutParams.MATCH_PARENT
        addView(foot, LayoutParams(width, LayoutParams.WRAP_CONTENT, Gravity.BOTTOM or Gravity.CENTER_HORIZONTAL).apply {
            if (width == LayoutParams.MATCH_PARENT) { marginStart = -dp(1); marginEnd = -dp(1) }
            bottomMargin = -dp(1)
        })
        clear()
    }

    // A round 40dp dark chip in the 48dp target, ringed white while a keyboard is on it.
    private fun chip() = StateListDrawable().apply {
        fun round(ring: Int) = InsetDrawable(GradientDrawable().apply {
            shape = GradientDrawable.OVAL
            setColor(Palette.alpha(Color.BLACK, 0.4f))
            if (ring > 0) setStroke(ring, Color.WHITE)
        }, dp(4))
        addState(intArrayOf(android.R.attr.state_focused), round(dp(2)))
        addState(intArrayOf(), round(0))
    }

    /** The room the system's bars and a camera's cutout take. */
    fun inset(left: Int, above: Int, right: Int, below: Int) {
        top.setPadding(left + dp(8), above + dp(8), right + dp(8), 0)
        foot.setPadding(dp(21), 0, dp(21), below + dp(1))
    }

    /** Where the frame is, and so where the camera's picture is read: the upper part, clear of the panel. */
    fun frame(width: Int, height: Int): RectF {
        val side = minOf(dpf(232), width - dpf(96), height * 0.45f)
        val x = width / 2f
        val y = height / 3f
        return RectF(x - side / 2, y - side / 2, x + side / 2, y + side / 2)
    }

    // Dimmed around the frame, so the white frame, buttons and status bar show over a bright
    // view, as of a screen or paper.
    override fun onDraw(canvas: Canvas) {
        val frame = frame(width, height)
        around.reset() // rewind() forgets the fill type, and the frame filled too.
        around.addRect(0f, 0f, width.toFloat(), height.toFloat(), Path.Direction.CW)
        around.addRoundRect(frame, dpf(8), dpf(8), Path.Direction.CW)
        canvas.drawPath(around, dim)
        canvas.drawRoundRect(frame, dpf(8), dpf(8), line)
    }

    /** Nothing read yet. */
    fun clear() {
        shows = false
        content.removeAllViews()
        content.addView(words("Point your camera at a QR code", 15f, palette.muted, 2).apply {
            gravity = Gravity.CENTER
            setPadding(0, dp(24), 0, dp(24))
        })
    }

    /** What a code holds, as Go words it (system.ScanPanel). */
    fun show(panel: JSONObject) {
        shows = true
        content.removeAllViews()
        val head = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; setPadding(0, dp(18), 0, dp(18)) }
        val icon = when (panel.optString("icon")) {
            "link" -> "globe"
            "app" -> "outside"
            "passkey", "wifi", "phone" -> panel.optString("icon")
            "camera", "bluetooth" -> "warn"
            else -> "text"
        }
        head.addView(FrameLayout(context).apply {
            background = rounded(palette.accentSoft, dpf(8))
            addView(IconView(context, icon, palette.icon, 22f), LayoutParams(dp(44), dp(44)))
            importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
        }, LinearLayout.LayoutParams(dp(44), dp(44)).apply { marginEnd = dp(14) })
        val said = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL; gravity = Gravity.CENTER_VERTICAL; minimumHeight = dp(44) }
        said.addView(words(panel.optString("title"), 17f, palette.text, 2, bold = true))
        said.addView(words(panel.optString("detail"), 14f, palette.muted, if (icon == "globe" || icon == "outside") 2 else 4).apply { setPadding(0, dp(2), 0, 0) })
        head.addView(said, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
        content.addView(head)
        // 56dp, here alone (docs/design-system.md): the phone is held out, with one thumb.
        content.addView(textButton(context, palette, panel.optString("button"), primary = true) { on.act(panel.optString("action")) }.apply {
            setTextSize(android.util.TypedValue.COMPLEX_UNIT_DIP, 17f)
        }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(56)))
        val other = panel.optString("other")
        if (other.isNotEmpty()) content.addView(textButton(context, palette, other) { on.act(panel.optString("otherAction")) }.apply {
            setTextSize(android.util.TypedValue.COMPLEX_UNIT_DIP, 15f)
        }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(48)).apply { topMargin = dp(8) })
        content.addView(View(context), LinearLayout.LayoutParams(1, dp(if (other.isEmpty()) 20 else 8)))
    }

    private fun words(said: String, size: Float, color: Int, lines: Int, bold: Boolean = false) = label(context, size, color, bold).apply {
        text = said
        setSingleLine(false)
        maxLines = lines
    }
}
