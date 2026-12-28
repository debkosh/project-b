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
import org.json.JSONArray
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
        background = if (primary) rounded(palette.accentFill, dpf(8)) else android.graphics.drawable.StateListDrawable().apply {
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
    inAccent(palette)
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
        input.inAccent(palette)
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
 * it is answered. The phone's back key answers no. A passkey's step takes no press in its first
 * half second (Wait); a page's own alert and the like only answer that page.
 */
@SuppressLint("ViewConstructor")
class PageDialog(context: Context, palette: Palette, private val dialog: JSONObject, private val send: (JSONObject) -> Unit,
                 private val answered: () -> Unit) : FrameLayout(context) {
    private var first: EditText? = null
    private var text: EditText? = null
    private var password: EditText? = null
    private val card = LinearLayout(context)
    private var over: Over? = null
    private val wait = if (dialog.optJSONObject("passkey") != null) Wait(this) { card } else null

    init {
        setBackgroundColor(Palette.alpha(palette.bar, 0.7f))
        isClickable = true
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        card.apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(24), dp(20), dp(16), dp(12))
            background = rounded(palette.surface, dpf(16))
            elevation = dpf(8)
            isClickable = true
        }
        val title = dialog.optString("title")
        // The card says it all, where a screen reader goes as it opens.
        card.contentDescription = Over.words(title, dialog.optString("message"))
        card.addView(label(context, 16f, palette.text, bold = true).apply { this.text = title; setSingleLine(false); importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO },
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
                if (wait?.early() != true) send(JSONObject().put("t", "answerPasskey").put("id", dialog.opt("id")).put("action", "account").put("text", i.toString()))
            }
            card.addView(rows, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(12); marginEnd = dp(8) })
        }
        val buttons = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.END }
        val cancel = dialog.optString("cancel")
        if (cancel.isNotEmpty()) buttons.addView(textButton(context, palette, cancel) { if (wait?.early() != true) answer(false) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(48)).apply { marginEnd = dp(8) })
        // A step with nothing to confirm, as a list to choose from, has no primary button.
        if (dialog.optString("ok", "OK").isNotEmpty()) buttons.addView(textButton(context, palette, dialog.optString("ok", "OK"), primary = true) { if (wait?.early() != true) answer(true) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(48)))
        card.addView(buttons, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(20) })
        addView(card, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.CENTER).apply { marginStart = dp(24); marginEnd = dp(24) })
        // A dialog says so to a screen reader and the driver, as the web's role=alertdialog.
        Over.plain(card, "android.app.AlertDialog")
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        over = Over.of(this).also { it.opened(this, Over.SHEETS, turn = { takeKeyboard() }) { card } }
        // It fades in, never grows, so its 48dp targets are 48dp from the first frame.
        alpha = 0f
        animate().alpha(1f).setDuration(Motion.ms(context)).setInterpolator(Motion.ease).start()
        wait?.start()
        send(JSONObject().put("t", "focusShell"))
    }

    // Its field's, once nothing lies over it.
    private fun takeKeyboard() {
        first?.let { f ->
            f.post {
                f.requestFocus()
                (context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager).showSoftInput(f, 0)
            }
        }
    }

    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        over?.closed(this)
        over = null
    }

    override fun dispatchTouchEvent(e: MotionEvent) = wait?.touch(e) == true || super.dispatchTouchEvent(e)
    override fun dispatchKeyEvent(e: android.view.KeyEvent) = wait?.key(e) == true || super.dispatchKeyEvent(e)
    override fun onWindowFocusChanged(on: Boolean) {
        super.onWindowFocusChanged(on)
        wait?.windowFocus(on)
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
 * a line or a body under it when there is one, then Cancel, or no, and the answer, filled with the accent, or
 * with the danger colour when it removes. It lies over what it is added to, a sheet or the
 * shell. A tap outside it is Cancel; so is the back key, which its owner sends to end(false).
 * said is what a screen reader hears after the title, where a body says it. answer gets true or
 * false, once.
 */
@SuppressLint("ViewConstructor")
class Confirm(context: Context, palette: Palette, title: String, line: String, yes: String, danger: Boolean,
              no: String = "Cancel", body: View? = null, said: String = line, waits: Boolean = false, private val answer: (Boolean) -> Unit) : FrameLayout(context) {
    // A question a page can bring up takes no press in its first half second (Wait).
    private val wait = if (waits) Wait(this) { card } else null
    override fun dispatchTouchEvent(e: MotionEvent) = wait?.touch(e) == true || super.dispatchTouchEvent(e)
    override fun dispatchKeyEvent(e: android.view.KeyEvent) = wait?.key(e) == true || super.dispatchKeyEvent(e)
    override fun onWindowFocusChanged(on: Boolean) {
        super.onWindowFocusChanged(on)
        wait?.windowFocus(on)
    }
    private var done = false
    private val card = LinearLayout(context)
    private var over: Over? = null

    init {
        setBackgroundColor(Palette.alpha(palette.bar, 0.7f))
        // Over a sheet's panel, which is raised.
        elevation = dpf(12)
        setOnClickListener { end(false) }
        importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        card.apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(24), dp(20), dp(16), dp(12))
            background = rounded(palette.surface, dpf(16), palette.line, dp(1))
            elevation = dpf(8)
            isClickable = true
            contentDescription = Over.words(title, said)
        }
        // The card says it all, where a screen reader goes as it opens.
        card.addView(label(context, 16f, palette.text, bold = true).apply { text = title; setSingleLine(false); importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { marginEnd = dp(8) })
        if (line.isNotEmpty()) card.addView(label(context, 14f, palette.muted).apply { text = line; setSingleLine(false) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(8); marginEnd = dp(8) })
        // It scrolls where the card has less room than it wants, at a large text size.
        if (body != null) card.addView(android.widget.ScrollView(context).apply { addView(body) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 0, 1f).apply { topMargin = dp(8); marginEnd = dp(8); height = LinearLayout.LayoutParams.WRAP_CONTENT })
        val buttons = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.END }
        // Cancel is outlined, as the web Mobile shell's: the border's colour, no fill.
        buttons.addView(textButton(context, palette, no, color = palette.text) { end(false) }.apply {
            background = android.graphics.drawable.StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_pressed), rounded(palette.press, dpf(8), palette.line, dp(1)))
                addState(intArrayOf(), rounded(Color.TRANSPARENT, dpf(8), palette.line, dp(1)))
            }
        },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(48)).apply { marginEnd = dp(8) })
        buttons.addView(textButton(context, palette, yes, primary = true) { if (wait?.early() != true) end(true) }.apply {
            if (danger) background = rounded(palette.danger, dpf(8))
        }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, dp(48)))
        card.addView(buttons, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = dp(20) })
        addView(card, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.CENTER).apply { marginStart = dp(24); marginEnd = dp(24) })
        // A dialog says so to a screen reader and the driver, as the web's role=alertdialog.
        Over.plain(card, "android.app.AlertDialog")
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        // In a sheet it is as far up as the sheet.
        over = Over.of(this).also { it.opened(this, if (parent is Sheet) 0 else Over.ALL) { card } }
        // It fades in, never grows, so its 48dp targets are 48dp from the first frame.
        alpha = 0f
        animate().alpha(1f).setDuration(Motion.ms(context)).setInterpolator(Motion.ease).start()
    }

    // Removed with what it lies over, as a sheet the back key closes: that is Cancel.
    override fun onDetachedFromWindow() {
        super.onDetachedFromWindow()
        over?.closed(this)
        over = null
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
 * What would be lost, in Go's words, as the web shells' LeavingLists (docs/leave-site.md): a
 * line over each list, then its rows. A page's is its icon, its title, which gives way first,
 * and its site; a file's its name, cut in the middle so its ending shows, and how far it is.
 */
fun leavingLists(context: Context, palette: Palette, lists: JSONArray): View = LinearLayout(context).apply {
    orientation = LinearLayout.VERTICAL
    val wide = LinearLayout.LayoutParams.MATCH_PARENT
    val fit = LinearLayout.LayoutParams.WRAP_CONTENT
    for (i in 0 until lists.length()) {
        val l = lists.getJSONObject(i)
        val pages = l.optString("kind") == "pages"
        addView(label(context, 14f, palette.muted).apply { text = l.optString("line"); setSingleLine(false) },
            LinearLayout.LayoutParams(wide, fit).apply { topMargin = dp(if (i > 0) 12 else 0); bottomMargin = dp(6) })
        val items = l.optJSONArray("items") ?: JSONArray()
        for (j in 0 until items.length()) {
            val row = items.getJSONObject(j)
            val note = row.optString("note")
            addView(LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                minimumHeight = dp(36)
                val icon = if (pages) FaviconView(context, palette, 16f).apply {
                    set(JSONObject().put("favicon", row.optString("icon")).put("url", "https://$note").put("title", row.optString("name")))
                } else IconView(context, "download", palette.icon)
                addView(icon, LinearLayout.LayoutParams(dp(16), dp(16)).apply { marginEnd = dp(8) })
                addView(label(context, 14f, palette.text).apply {
                    text = row.optString("name")
                    if (!pages) ellipsize = android.text.TextUtils.TruncateAt.MIDDLE
                }, LinearLayout.LayoutParams(0, fit, 1f))
                if (note.isNotEmpty()) addView(label(context, 14f, palette.muted).apply { text = note; maxWidth = dp(140) },
                    LinearLayout.LayoutParams(fit, fit).apply { marginStart = dp(8) })
            }, LinearLayout.LayoutParams(wide, fit))
        }
        if (l.optString("more").isNotEmpty()) addView(label(context, 14f, palette.muted).apply {
            text = l.optString("more")
            gravity = Gravity.CENTER_VERTICAL
            minimumHeight = dp(36)
        }, LinearLayout.LayoutParams(wide, fit).apply { marginStart = dp(24) })
    }
}

/**
 * The download bar, as the web Mobile shell's DownloadBar.svelte: floating over the foot of
 * the page, above the bars, saying Go's download news (core/app/downloads.go) as it comes,
 * its mark, its words in two lines at most, and its buttons. This only draws; the shell says
 * when it shows. A press keeps it while held; a swipe sideways or down slides it off. A tap on
 * its words goes to onName, which opens Downloads, or the file once it is done; a press held to
 * keep the bar is not a tap. It takes no press in its first half second, nor in the
 * first as its file is done, when Open comes (Wait).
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
    var news: JSONObject? = null
        private set
    var onName: (JSONObject) -> Unit = {}
    // Whether the last press was held past a tap's time.
    private var pressLong = false
    private var wait: Wait? = null
    // Which download it shows, and its state, whose change starts wait again.
    private var shown = ""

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
        val now = "${m.opt("id")} ${m.optString("state")}"
        if (now != shown) wait = Wait(this) { this }
        shown = now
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
        text.setOnClickListener { if (!pressLong && wait?.early() != true) onName(m) }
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
                addView(textButton(context, palette, name, color = palette.icon) { if (wait?.early() != true) act(m, action) },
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
                setOnClickListener { if (wait?.early() != true) act(m, action) }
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

    override fun dispatchTouchEvent(e: MotionEvent) = wait?.touch(e) == true || super.dispatchTouchEvent(e)
    override fun dispatchKeyEvent(e: android.view.KeyEvent) = wait?.key(e) == true || super.dispatchKeyEvent(e)
    override fun onWindowFocusChanged(on: Boolean) {
        super.onWindowFocusChanged(on)
        wait?.windowFocus(on)
    }

    fun hide() {
        news = null
        wait = null
        shown = ""
        animate().cancel()
        translationX = 0f
        translationY = 0f
        translationZ = 0f
        alpha = 1f
        for (i in 0 until childCount) getChildAt(i).alpha = 1f
        visibility = GONE
    }

    // A swipe sideways or down puts it away (SwipeAway, the web shells' ui/swipeAway.js): past
    // the slop the bar follows the finger along the way that won, riding over the toolbar; past
    // a third of its width sideways or half its height down it is armed, its contents at half
    // with a tick; let go armed, or flung, it slides off that way, short it eases back. With
    // reduced motion a swipe past the slop puts it away at once. A press keeps it while held.
    private var pressedAt = 0L
    private val swipe = SwipeAway(this, { listOf("sideways", "down") }, { _, _ -> swiped() }, lift = 8f,
        held = { on, moved ->
            if (on) {
                pressedAt = android.os.SystemClock.uptimeMillis()
                animate().cancel()
            } else {
                pressLong = moved || android.os.SystemClock.uptimeMillis() - pressedAt > 500
            }
            held(on)
        })

    override fun onInterceptTouchEvent(e: MotionEvent) = swipe.onIntercept(e)

    // The bar takes a press on itself, so it never reaches the page under it.
    @SuppressLint("ClickableViewAccessibility")
    override fun onTouchEvent(e: MotionEvent) = swipe.onTouch(e)

    override fun getAccessibilityClassName(): CharSequence = "android.view.ViewGroup"
}
