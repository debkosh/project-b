package dev.projectb.browser

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Color
import android.graphics.Typeface
import android.text.Editable
import android.text.InputType
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.TextWatcher
import android.text.style.StyleSpan
import android.util.TypedValue
import android.view.Gravity
import android.view.KeyEvent
import android.view.MotionEvent
import android.view.View
import android.view.inputmethod.EditorInfo
import android.view.inputmethod.InputMethodManager
import android.widget.EditText
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.TextView
import org.json.JSONObject

// The native Mobile shell's daily-driver parts (docs/daily-driver.md), each the web Mobile
// shell's: the find bar and a page's dialog. Downloads is a page of ours, in a tab.

/** A text button of the design system: 48dp high, its words in the accent, or white on it. */
fun textButton(context: Context, palette: Palette, words: String, primary: Boolean = false, color: Int? = null, outlined: Boolean = false, run: () -> Unit) =
    label(context, 14f, if (primary) palette.onAccent else (color ?: if (outlined) palette.text else palette.accent), bold = true).apply {
        text = words
        gravity = Gravity.CENTER
        setPadding(dp(16), 0, dp(16), 0)
        isClickable = true
        setOnClickListener { run() }
        background = if (primary) rounded(palette.accent, dpf(8)) else android.graphics.drawable.StateListDrawable().apply {
            val line = if (outlined) dp(1) else 0
            addState(intArrayOf(android.R.attr.state_pressed), rounded(palette.press, dpf(8), palette.line, line))
            if (outlined) addState(intArrayOf(), rounded(palette.surface, dpf(8), palette.line, line))
        }
        asButton(this, words)
    }

private fun field(context: Context, palette: Palette, name: String) = EditText(context).apply {
    setSingleLine(true)
    setTextSize(TypedValue.COMPLEX_UNIT_DIP, 14f)
    setTextColor(palette.text)
    setHintTextColor(palette.muted)
    background = rounded(palette.surface, dpf(8), palette.line, dp(1))
    setPadding(dp(12), 0, dp(12), 0)
    contentDescription = name
}

/**
 * Find in page, in the toolbar's place while the shown tab's search is open: what is typed
 * searches as it changes, the count at the field's end; the arrows and the keyboard's Enter go
 * to the match after or before; × closes it, as the phone's back key does.
 */
@SuppressLint("ViewConstructor")
class FindBar(context: Context, private val send: (JSONObject) -> Unit, private val closed: () -> Unit) : Bar(context) {
    private val box = FrameLayout(context)
    val input = EditText(context)
    private val count = TextView(context)
    private val up = IconButton(context, "up", "Previous match")
    private val down = IconButton(context, "down", "Next match")
    private val close = IconButton(context, "close", "Close find")
    private var tab = 0L
    // The tab whose text the field shows: it follows Go's only when another tab's search shows.
    private var shownTab = 0L

    init {
        setPadding(dp(8), 1, 0, 0)
        input.apply {
            background = null
            setSingleLine(true)
            setTextSize(TypedValue.COMPLEX_UNIT_DIP, 14f)
            setPadding(dp(14), 0, dp(56), 0)
            hint = "Find in page"
            contentDescription = "Find in page"
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
            imeOptions = EditorInfo.IME_ACTION_SEARCH or EditorInfo.IME_FLAG_NO_EXTRACT_UI
            addTextChangedListener(object : TextWatcher {
                override fun beforeTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) {}
                override fun onTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) {}
                override fun afterTextChanged(s: Editable?) {
                    if (hasFocus()) send(JSONObject().put("t", "findText").put("tab", tab).put("text", text.toString()))
                }
            })
        }
        onEnter(input) { next(true) }
        count.setTextSize(TypedValue.COMPLEX_UNIT_DIP, 12f)
        count.gravity = Gravity.CENTER_VERTICAL or Gravity.END
        count.setPadding(0, 0, dp(14), 0)
        box.addView(input, FrameLayout.LayoutParams(FrameLayout.LayoutParams.MATCH_PARENT, FrameLayout.LayoutParams.MATCH_PARENT))
        box.addView(count, FrameLayout.LayoutParams(FrameLayout.LayoutParams.WRAP_CONTENT, FrameLayout.LayoutParams.MATCH_PARENT, Gravity.END))
        addView(box, LayoutParams(0, dp(48), 1f).apply { marginEnd = dp(4) })
        up.setOnClickListener { next(false) }
        down.setOnClickListener { next(true) }
        close.setOnClickListener { close() }
        for (b in listOf(up, down, close)) addView(b, LayoutParams(dp(48), dp(48)))
    }

    private fun next(forward: Boolean) = send(JSONObject().put("t", "findNext").put("tab", tab).put("forward", forward))

    fun close() {
        send(JSONObject().put("t", "findClose").put("tab", tab))
        closed()
    }

    /** Go's search for the shown tab: its text, and the count as "active/matches". */
    fun show(palette: Palette, find: JSONObject) {
        tab = find.optLong("tab")
        setBackgroundColor(palette.bar)
        line = palette.line
        box.background = android.graphics.drawable.InsetDrawable(rounded(palette.surface, dpf(20)), 0, dp(4), 0, dp(4))
        box.setPadding(0, 0, 0, 0)
        input.setTextColor(palette.text)
        input.setHintTextColor(palette.muted)
        if (tab != shownTab) {
            shownTab = tab
            input.setText(find.optString("text"))
        }
        val text = find.optString("text")
        val matches = find.optInt("matches")
        count.text = if (text.isEmpty()) "" else if (matches > 0) "${find.optInt("active")}/$matches" else "0/0"
        count.setTextColor(if (text.isNotEmpty() && matches == 0) palette.danger else palette.muted)
        for (b in listOf(up, down, close)) { b.ink = palette.icon; b.press = palette.press }
        up.isEnabled = matches > 0
        down.isEnabled = matches > 0
    }

    /** focusFind's answer: the keyboard in the field, its text selected. */
    fun focus() {
        send(JSONObject().put("t", "focusShell"))
        post {
            input.requestFocus()
            input.selectAll()
            (context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager).showSoftInput(input, 0)
        }
    }
}

/**
 * A site's passkeys here, a row each with a hairline between, a tap choosing one. With site,
 * each has the site's letter in a tile, as in Settings' Passkeys.
 */
fun accountRows(context: Context, palette: Palette, accounts: org.json.JSONArray, site: String = "", choose: (Int) -> Unit): View {
    val rows = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        background = rounded(Color.TRANSPARENT, dpf(8), palette.line, dp(1))
    }
    for (i in 0 until accounts.length()) {
        val account = accounts.getJSONObject(i)
        val secondary = account.optString("secondary")
        val row = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(12), dp(8), dp(12), dp(8))
            minimumHeight = dp(56)
            isClickable = true
            isFocusable = true
            contentDescription = if (secondary.isEmpty()) account.optString("title") else account.optString("title") + ", " + secondary
            setOnClickListener { choose(i) }
        }
        if (site.isNotEmpty()) row.addView(label(context, 14f, palette.accent, bold = true).apply {
            text = site.take(1).uppercase()
            gravity = Gravity.CENTER
            background = rounded(palette.accentSoft, dpf(6))
            importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO
        }, LinearLayout.LayoutParams(row.dp(32), row.dp(32)).apply { marginEnd = row.dp(12) })
        val names = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
        names.addView(label(context, 15f, if (account.optBoolean("unnamed")) palette.muted else palette.text).apply { text = account.optString("title") })
        if (secondary.isNotEmpty()) names.addView(label(context, 13f, palette.muted).apply { text = secondary })
        row.addView(names, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
        if (i > 0) rows.addView(View(context).apply { setBackgroundColor(palette.line) }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1))
        rows.addView(row, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT))
    }
    return rows
}

/**
 * A page's alert, confirm, prompt, leave-page question or sign-in, in the middle of the screen
 * over the dimmed window, as a phone's dialogs are, fading in. Go words it; the page waits until
 * it is answered. The phone's back key answers no.
 */
@SuppressLint("ViewConstructor")
class PageDialog(context: Context, palette: Palette, private val dialog: JSONObject, private val send: (JSONObject) -> Unit,
                 private val answered: () -> Unit) : FrameLayout(context) {
    private var first: EditText? = null
    private var text: EditText? = null
    private var password: EditText? = null

    init {
        setBackgroundColor(Palette.alpha(palette.bar, 0.7f))
        isClickable = true
        val card = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(24), dp(20), dp(16), dp(12))
            background = rounded(palette.surface, dpf(16))
            elevation = dpf(8)
            isClickable = true
        }
        val title = dialog.optString("title")
        card.contentDescription = title
        card.addView(label(context, 16f, palette.text, bold = true).apply { this.text = title; setSingleLine(false) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { marginEnd = dp(8) })
        val message = dialog.optString("message")
        if (message.isNotEmpty()) {
            val host = dialog.optString("host")
            val words = SpannableStringBuilder(message)
            val at = if (host.isNotEmpty()) message.indexOf(host) else -1
            if (at >= 0) words.setSpan(StyleSpan(Typeface.BOLD), at, at + host.length, Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
            card.addView(label(context, 14f, palette.text).apply { this.text = words; setSingleLine(false); maxLines = 12 },
                LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(12); marginEnd = dp(8) })
        }
        fun place(v: View) = card.addView(v, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(48)).apply { topMargin = dp(12); marginEnd = dp(8) })
        when (dialog.optString("kind")) {
            "prompt" -> text = field(context, palette, message.ifEmpty { "Answer" }).apply {
                setText(dialog.optString("defaultText"))
                imeOptions = EditorInfo.IME_ACTION_DONE or EditorInfo.IME_FLAG_NO_EXTRACT_UI
            }.also { onEnter(it) { answer(true) }; place(it); first = it }
            "signin" -> {
                val realm = dialog.optString("realm")
                if (realm.isNotEmpty()) card.addView(label(context, 12f, palette.muted).apply { this.text = "The site says: “$realm”"; setSingleLine(false) },
                    LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(8) })
                card.addView(label(context, 12f, palette.muted).apply { this.text = "Username" },
                    LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(12) })
                text = field(context, palette, "Username").apply {
                    inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
                    imeOptions = EditorInfo.IME_ACTION_NEXT or EditorInfo.IME_FLAG_NO_EXTRACT_UI
                }.also { card.addView(it, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(48)).apply { topMargin = dp(4); marginEnd = dp(8) }); first = it }
                card.addView(label(context, 12f, palette.muted).apply { this.text = "Password" },
                    LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(12) })
                password = field(context, palette, "Password").apply {
                    inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD
                    imeOptions = EditorInfo.IME_ACTION_DONE or EditorInfo.IME_FLAG_NO_EXTRACT_UI
                }.also { onEnter(it) { answer(true) } }.also { card.addView(it, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, dp(48)).apply { topMargin = dp(4); marginEnd = dp(8) }) }
                if (dialog.optBoolean("insecure")) card.addView(label(context, 12f, palette.danger).apply {
                    this.text = "This connection isn't secure: your password will be sent as plain text."; setSingleLine(false)
                }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(8) })
            }
        }
        // A passkey request's sign-in (docs/passkeys.md): the site's passkeys here, a row
        // each, a tap choosing one.
        dialog.optJSONObject("passkey")?.optJSONArray("accounts")?.let { accounts ->
            val rows = accountRows(context, palette, accounts) { i ->
                send(JSONObject().put("t", "answerPasskey").put("id", dialog.opt("id")).put("action", "account").put("text", i.toString()))
            }
            card.addView(rows, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(12); marginEnd = dp(8) })
        }
        val buttons = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.END }
        val cancel = dialog.optString("cancel")
        if (cancel.isNotEmpty()) buttons.addView(textButton(context, palette, cancel) { answer(false) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(48)).apply { marginEnd = dp(8) })
        // A step with nothing to confirm, as a list to choose from, has no primary button.
        if (dialog.optString("ok", "OK").isNotEmpty()) buttons.addView(textButton(context, palette, dialog.optString("ok", "OK"), primary = true) { answer(true) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(48)))
        card.addView(buttons, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(20) })
        addView(card, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.CENTER).apply { marginStart = dp(24); marginEnd = dp(24) })
        // A dialog says so to a screen reader and the driver, as the web's role=alertdialog.
        card.accessibilityDelegate = object : AccessibilityDelegate() {
            override fun onInitializeAccessibilityNodeInfo(host: View, info: android.view.accessibility.AccessibilityNodeInfo) {
                super.onInitializeAccessibilityNodeInfo(host, info)
                info.className = "android.app.AlertDialog"
            }
        }
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        // It fades in, never grows, so its 48dp targets are 48dp from the first frame.
        alpha = 0f
        animate().alpha(1f).setDuration(Motion.ms(context)).setInterpolator(Motion.ease).start()
        send(JSONObject().put("t", "focusShell"))
        first?.let { f ->
            f.post {
                f.requestFocus()
                (context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager).showSoftInput(f, 0)
            }
        }
    }

    fun answer(yes: Boolean) {
        send(JSONObject().put("t", "answerDialog").put("id", dialog.opt("id")).put("ok", yes)
            .put("text", if (yes) text?.text?.toString() ?: "" else "")
            .put("password", if (yes) password?.text?.toString() ?: "" else ""))
        (context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager).hideSoftInputFromWindow(windowToken, 0)
        answered()
    }
}


/**
 * The shell's own question before something that can't be taken back or opens a lot: a held
 * row's Delete, Close group, Go's question before a big folder's Open all. The web Mobile
 * shell's small dialog, drawn by us as a page's dialog is: over the dimmed window, the title,
 * a line under it when there is one, then Cancel and the answer, filled with the accent, or
 * with the danger colour when it removes. It lies over what it is added to, a sheet or the
 * shell. A tap outside it is Cancel; so is the back key, which its owner sends to end(false).
 * answer gets true or false, once.
 */
@SuppressLint("ViewConstructor")
class Confirm(context: Context, palette: Palette, title: String, line: String, yes: String, danger: Boolean,
              private val answer: (Boolean) -> Unit) : FrameLayout(context) {
    private var done = false

    init {
        setBackgroundColor(Palette.alpha(palette.bar, 0.7f))
        // Over a sheet's panel, which is raised.
        elevation = dpf(12)
        setOnClickListener { end(false) }
        val card = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(24), dp(20), dp(16), dp(12))
            background = rounded(palette.surface, dpf(16), palette.line, dp(1))
            elevation = dpf(8)
            isClickable = true
            contentDescription = title
        }
        card.addView(label(context, 16f, palette.text, bold = true).apply { text = title; setSingleLine(false) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { marginEnd = dp(8) })
        if (line.isNotEmpty()) card.addView(label(context, 14f, palette.muted).apply { text = line; setSingleLine(false) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(8); marginEnd = dp(8) })
        val buttons = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.END }
        // Cancel is outlined, as the web Mobile shell's: the border's colour, no fill.
        buttons.addView(textButton(context, palette, "Cancel", color = palette.text) { end(false) }.apply {
            background = android.graphics.drawable.StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_pressed), rounded(palette.press, dpf(8), palette.line, dp(1)))
                addState(intArrayOf(), rounded(Color.TRANSPARENT, dpf(8), palette.line, dp(1)))
            }
        },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(48)).apply { marginEnd = dp(8) })
        buttons.addView(textButton(context, palette, yes, primary = true) { end(true) }.apply {
            if (danger) background = rounded(palette.danger, dpf(8))
        }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(48)))
        card.addView(buttons, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(20) })
        addView(card, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.CENTER).apply { marginStart = dp(24); marginEnd = dp(24) })
        // A dialog says so to a screen reader and the driver, as the web's role=alertdialog.
        card.accessibilityDelegate = object : AccessibilityDelegate() {
            override fun onInitializeAccessibilityNodeInfo(host: View, info: android.view.accessibility.AccessibilityNodeInfo) {
                super.onInitializeAccessibilityNodeInfo(host, info)
                info.className = "android.app.AlertDialog"
            }
        }
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        // It fades in, never grows, so its 48dp targets are 48dp from the first frame.
        alpha = 0f
        animate().alpha(1f).setDuration(Motion.ms(context)).setInterpolator(Motion.ease).start()
    }

    // Removed with what it lies over, as a sheet the back key closes: that is Cancel.
    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        if (done) return
        done = true
        answer(false)
    }

    fun end(yes: Boolean) {
        if (done) return
        done = true
        (parent as? android.view.ViewGroup)?.removeView(this)
        answer(yes)
    }
}


/**
 * The download bar, as the web Mobile shell's DownloadBar.svelte: floating over the foot of
 * the page, above the bars, saying Go's download news (core/app/downloads.go) as it comes,
 * its mark, its words in two lines at most, and its buttons. This only draws; the shell says
 * when it shows. A press keeps it while held; a swipe sideways or down slides it off. A tap on
 * its words goes to onName, which opens Downloads, or the file once it is done; a press held to
 * keep the bar is not a tap.
 */
@SuppressLint("ViewConstructor")
class DownloadBar(
    context: Context,
    private val act: (JSONObject, String) -> Unit,
    private val swiped: () -> Unit,
    private val held: (Boolean) -> Unit,
) : LinearLayout(context) {
    private val mark = IconView(context, "download", 0)
    // A running one's Pause (Resume) and Cancel, a queued one's Start now, and a failed one's
    // Retry, are icons, as the web shell's, so the name has the room; Open and Allow stay words.
    private val icons = mapOf("pause" to "pause", "resume" to "play", "start" to "play", "cancel" to "square", "retry" to "retry")
    private val words = label(context, 14f, 0)
    // The question an offer asks, on its own line, so a long name never hides it.
    private val ask = label(context, 14f, 0)
    private val text = LinearLayout(context)
    private var x0 = 0f
    private var y0 = -1f
    var news: JSONObject? = null
        private set
    var onName: (JSONObject) -> Unit = {}
    // Whether the last press was held past a tap's time.
    private var pressLong = false

    init {
        orientation = HORIZONTAL
        gravity = Gravity.CENTER_VERTICAL
        minimumHeight = dp(48)
        setPadding(dp(16), 0, dp(4), 0)
        elevation = dpf(6)
        text.orientation = VERTICAL
        text.setPadding(0, dp(6), 0, dp(6))
        text.addView(words)
        text.addView(ask)
        contentDescription = "Download"
        visibility = GONE
    }

    fun show(palette: Palette, m: JSONObject) {
        news = m
        background = rounded(palette.surface, dpf(8), palette.line, dp(1))
        removeAllViews()
        mark.icon = m.optString("mark", "download")
        mark.color = if (mark.icon == "warn") palette.danger else palette.icon
        words.setTextColor(palette.text)
        words.text = m.optString("words")
        // Two lines at most, so a failure's reason isn't cut off; over a question, one.
        val question = m.optString("ask")
        words.isSingleLine = question.isNotEmpty()
        if (question.isEmpty()) words.maxLines = 2
        words.ellipsize = android.text.TextUtils.TruncateAt.END
        ask.setTextColor(palette.text)
        ask.text = question
        ask.visibility = if (question.isEmpty()) GONE else VISIBLE
        // The words, but an offer's, whose answer is Allow, open what the download is.
        text.setOnClickListener { if (!pressLong) onName(m) }
        text.isClickable = question.isEmpty()
        addView(mark, LayoutParams(dp(20), dp(20)).apply { marginEnd = dp(12) })
        addView(text, LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        val actions = m.optJSONArray("actions")
        for (i in 0 until (actions?.length() ?: 0)) {
            val a = actions!!.getJSONObject(i)
            val action = a.optString("action")
            val name = a.optString("label")
            val icon = icons[action]
            if (icon == null) {
                addView(textButton(context, palette, name, color = palette.icon) { act(m, action) },
                    LayoutParams(LayoutParams.WRAP_CONTENT, dp(48)))
                continue
            }
            // Pause (Resume), Cancel and Retry: a 44dp round icon in a 48dp target, named by
            // Go's word for TalkBack and in Android's tooltip on a long press.
            addView(IconButton(context, icon, name).apply {
                ink = palette.icon
                press = palette.press
                ring = 22f
                tooltipText = name
                setOnClickListener { act(m, action) }
            }, LayoutParams(dp(48), dp(48)))
        }
        visibility = VISIBLE
        translationX = 0f
        if (!reducedMotion(context)) {
            translationY = dpf(16)
            alpha = 0f
            animate().translationY(0f).alpha(1f).setDuration(Motion.ms(context)).setInterpolator(Motion.ease).start()
        }
    }

    fun hide() {
        news = null
        animate().cancel()
        translationX = 0f
        translationY = 0f
        translationZ = 0f
        alpha = 1f
        for (i in 0 until childCount) getChildAt(i).alpha = 1f
        visibility = GONE
    }

    // The bar takes a press on itself, so it never reaches the page under it.
    override fun onTouchEvent(e: MotionEvent): Boolean = true

    // Once a drag has its way, the bar takes the rest of the press from its buttons.
    override fun onInterceptTouchEvent(e: MotionEvent): Boolean = axis == 1 || axis == 2

    // A swipe sideways or down puts it away, as the web shells' ui/swipeAway.js: past the slop,
    // 8dp, so a tap on a button never drags it, the bar follows the finger along the way that
    // won, never diagonally or up. Once letting go would put it away, past a third of its width
    // sideways or half its height down, it is armed: half its opacity at once, with a tick, and
    // whole again if the finger comes back short. Let go armed, or on a fling, it slides off
    // that way; short of it, it eases back. Reduced motion: a swipe past the slop puts it away
    // at once, with no follow. axis: 0 none yet, 1 sideways, 2 down, 3 another way (left alone).
    private var axis = 0
    private var armed = false
    private var velocity: android.view.VelocityTracker? = null

    // The tracker takes the finger on the screen: the bar moves under it, so the bar's own
    // coordinates would show no speed.
    private fun track(e: MotionEvent) {
        val onScreen = MotionEvent.obtain(e)
        onScreen.setLocation(e.rawX, e.rawY)
        velocity?.addMovement(onScreen)
        onScreen.recycle()
    }

    override fun dispatchTouchEvent(e: MotionEvent): Boolean {
        if (e.actionMasked != MotionEvent.ACTION_DOWN) track(e)
        when (e.actionMasked) {
            MotionEvent.ACTION_DOWN -> {
                x0 = e.rawX
                y0 = e.rawY
                axis = 0
                armed = false
                animate().cancel()
                velocity?.recycle()
                velocity = android.view.VelocityTracker.obtain()
                track(e)
                held(true)
            }
            MotionEvent.ACTION_MOVE -> if (y0 >= 0) {
                val dx = e.rawX - x0
                val dy = e.rawY - y0
                if (axis == 0 && Math.hypot(dx.toDouble(), dy.toDouble()) >= dpf(8)) {
                    axis = if (Math.abs(dx) >= Math.abs(dy)) 1 else if (dy > 0) 2 else 3
                    if (axis != 3 && reducedMotion(context)) {
                        y0 = -1f
                        axis = 0
                        held(false)
                        swiped()
                        return true
                    }
                }
                if (axis == 1 || axis == 2) {
                    // Over the toolbar while it is dragged, so how far it has gone stays in sight.
                    translationZ = dpf(8)
                    val d = if (axis == 1) dx else Math.max(0f, dy)
                    if (axis == 1) translationX = d else translationY = d
                    val now = Math.abs(d) > (if (axis == 1) width / 3f else height / 2f)
                    if (now != armed) {
                        armed = now
                        fade(if (now) 0.5f else 1f)
                        if (now) performHapticFeedback(android.view.HapticFeedbackConstants.CLOCK_TICK)
                    }
                }
            }
            MotionEvent.ACTION_UP -> {
                pressLong = axis != 0 || e.eventTime - e.downTime > 500
                val dx = e.rawX - x0
                val dy = e.rawY - y0
                val v = velocity?.let { it.computeCurrentVelocity(1); if (axis == 1) it.xVelocity else it.yVelocity } ?: 0f
                velocity?.recycle()
                velocity = null
                // Half a pixel a millisecond, the way it moved, is a fling.
                val away = y0 >= 0 && (
                    (axis == 1 && (Math.abs(dx) > width / 3f || (Math.abs(v) > 0.5f && Math.signum(v) == Math.signum(dx)))) ||
                        (axis == 2 && (dy > height / 2f || v > 0.5f)))
                val way = axis
                y0 = -1f
                axis = 0
                armed = false
                held(false)
                if (away) {
                    super.dispatchTouchEvent(e)
                    slideOff(way, dx)
                    return true
                }
                settle()
            }
            MotionEvent.ACTION_CANCEL -> {
                y0 = -1f
                axis = 0
                armed = false
                velocity?.recycle()
                velocity = null
                held(false)
                settle()
            }
        }
        return super.dispatchTouchEvent(e)
    }

    // Armed, its contents at half and its surface solid, so they never mix with what is under it.
    private fun fade(to: Float) {
        for (i in 0 until childCount) {
            getChildAt(i).animate().alpha(to).setDuration(Motion.ms(context)).setInterpolator(Motion.ease).start()
        }
    }

    private fun settle() {
        fade(1f)
        if (translationX != 0f || translationY != 0f || alpha != 1f) {
            animate().translationX(0f).translationY(0f).alpha(1f).setDuration(Motion.ms(context)).setInterpolator(Motion.ease)
                .withEndAction { translationZ = 0f }.start()
        } else {
            translationZ = 0f
        }
    }

    private fun slideOff(way: Int, dx: Float) {
        if (reducedMotion(context)) {
            swiped()
            return
        }
        val a = animate().alpha(0f).setDuration(Motion.ms(context)).setInterpolator(Motion.ease)
        if (way == 1) a.translationX(Math.signum(dx) * (rootView.width.toFloat())) else a.translationY(height + dpf(24))
        a.withEndAction {
            translationZ = 0f
            swiped()
        }.start()
    }

    override fun getAccessibilityClassName(): CharSequence = "android.view.ViewGroup"
}
