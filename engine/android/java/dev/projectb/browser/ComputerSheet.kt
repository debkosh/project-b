package dev.projectb.browser

import android.animation.ValueAnimator
import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Typeface
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.style.StyleSpan
import android.view.Gravity
import android.view.View
import android.view.animation.LinearInterpolator
import android.widget.FrameLayout
import android.widget.LinearLayout
import org.json.JSONObject

/**
 * A computer's passkey request, from its QR code (docs/passkeys.md, The sheet): a dialog of no
 * tab, as one bottom sheet from the scan to the end. Go words each step, and [show] draws it in
 * the sheet that is up. Swiped down, or the back key, is the step's Cancel; a tap beside it
 * does nothing, as the person's eyes are on the computer. Each step's first half second takes no
 * press (Wait).
 */
@SuppressLint("ViewConstructor")
class ComputerSheet(context: Context, private val palette: Palette, private val send: (JSONObject) -> Unit) : FrameLayout(context) {
    private val sheet = Sheet(context, "Passkey", palette) { answer(false) }
    private var id: Any? = null

    init {
        sheet.setOnClickListener {}
        sheet.above = Over.SHEETS
        addView(sheet, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
    }

    fun answer(yes: Boolean) = send(JSONObject().put("t", "answerDialog").put("id", id).put("ok", yes))

    fun show(dialog: JSONObject) {
        id = dialog.opt("id")
        val wait = Wait(sheet) { sheet.title ?: sheet }
        sheet.wait = wait
        val step = dialog.optJSONObject("passkey")
        val c = sheet.content
        c.removeAllViews()
        c.setPadding(dp(20), 0, dp(20), dp(8))
        sheet.contentDescription = dialog.optString("title")
        fun place(v: View, above: Int) = c.addView(v, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(above) })
        if (step?.optBoolean("busy") == true) c.addView(WaitBar(context, palette), LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(3)).apply { bottomMargin = dp(8) })
        place(label(context, 17f, palette.text, bold = true).apply {
            sheet.title = this
            text = dialog.optString("title")
            setSingleLine(false)
            accessibilityLiveRegion = View.ACCESSIBILITY_LIVE_REGION_POLITE
        }, 4)
        val message = dialog.optString("message")
        val host = dialog.optString("host")
        if (message.isNotEmpty()) place(label(context, 15f, palette.muted).apply {
            val words = SpannableStringBuilder(message)
            val at = if (host.isNotEmpty()) message.indexOf(host) else -1
            if (at >= 0) words.setSpan(StyleSpan(Typeface.BOLD), at, at + host.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            text = words
            setSingleLine(false)
            setLineSpacing(0f, 1.2f)
        }, 8)
        step?.optJSONArray("accounts")?.let { accounts ->
            // Many accounts scroll, so Cancel stays on the screen.
            val rows = accountRows(context, palette, accounts, host) { i ->
                if (!wait.early()) send(JSONObject().put("t", "answerPasskey").put("id", id).put("action", "account").put("text", i.toString()))
            }
            place(Scroller(context, resources.displayMetrics.heightPixels / 2).apply { isNestedScrollingEnabled = true; addView(rows) }, 12)
        }
        val buttons = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.END }
        fun button(words: String, primary: Boolean, yes: Boolean) = buttons.addView(textButton(context, palette, words, primary, outlined = !primary) { if (!wait.early()) answer(yes) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(48)).apply { marginStart = dp(8) })
        dialog.optString("cancel").let { if (it.isNotEmpty()) button(it, false, false) }
        dialog.optString("ok").let { if (it.isNotEmpty()) button(it, true, true) }
        place(buttons, 16)
    }

    // A list no taller than most.
    private class Scroller(context: Context, private val most: Int) : android.widget.ScrollView(context) {
        override fun onMeasure(width: Int, height: Int) = super.onMeasure(width, MeasureSpec.makeMeasureSpec(most, MeasureSpec.AT_MOST))
    }
}

/** A thin bar with a piece that moves along it while something is waited for; still with reduced motion. */
private class WaitBar(context: Context, palette: Palette) : View(context) {
    private val track = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = palette.accentSoft }
    private val piece = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = palette.accent }
    private var at = 0.5f
    private var moving: ValueAnimator? = null

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        if (reducedMotion(context)) return
        moving = ValueAnimator.ofFloat(0f, 1f).apply {
            duration = 1400
            repeatCount = ValueAnimator.INFINITE
            interpolator = LinearInterpolator()
            addUpdateListener { at = it.animatedValue as Float; invalidate() }
            start()
        }
    }

    override fun onDetachedFromWindow() {
        moving?.cancel()
        super.onDetachedFromWindow()
    }

    override fun onDraw(canvas: Canvas) {
        val r = height / 2f
        val long = width * 0.38f
        val x = -long + (width + long) * at
        canvas.drawRoundRect(0f, 0f, width.toFloat(), height.toFloat(), r, r, track)
        canvas.drawRoundRect(maxOf(0f, x), 0f, minOf(width.toFloat(), x + long), height.toFloat(), r, r, piece)
    }
}
