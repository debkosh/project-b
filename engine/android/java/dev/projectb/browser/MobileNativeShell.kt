package dev.projectb.browser

import android.annotation.SuppressLint
import android.content.Context
import android.content.res.Configuration
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Typeface
import android.text.Editable
import android.text.InputType
import android.text.TextWatcher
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
import kotlin.math.abs

/**
 * The Mobile shell drawn with Android's views, mkshell in the registry, beside the web one and
 * of the same design (docs/shells.md, "The mobile shell", and the spec it was built from), so the
 * owner can compare the feel of the two. Everything at the thumb: the page, and under it one 48dp
 * bar with the address pill, the tab count and ⋯; the address bar can sit on top instead, as a
 * setting has it. Everything else is a sheet one of them opens: the switcher over the page, the
 * rest from the bottom.
 *
 * It is a shell without the SDK (docs/shells.md, "A shell without the SDK"): it keeps Go's state
 * from the snapshot and the messages after it, draws it, reports its layout in dp, which are the
 * web shell's CSS pixels on a phone, and gives a page the keyboard only once a layout shows it.
 */
@SuppressLint("ViewConstructor")
class MobileNativeShell(context: Context, private val sender: ShellSender) :
    FrameLayout(context), NativeShell {

    override val view: View
        get() = this

    private val density = resources.displayMetrics.density

    // Go's state, as the snapshot and the messages after it leave it.
    private var tabs = listOf<JSONObject>()
    private var active = 0L
    private var groups = listOf<JSONObject>()
    private var workspaces = listOf<JSONObject>()
    private var update: JSONObject? = null
    // Go's word on the extensions, null while they are off.
    private var extensions: JSONObject? = null
    private var tones: JSONObject? = null
    private var theme = "system"
    private var addressBarPosition = "bottom"
    // How much the new tab, the bookmarks and the switcher fit (docs/design-system.md, On a
    // phone), and whether the switcher is a list: Go's prefs density and switcherView.
    private var fit = "compact"
    private var switcherView = "list"
    private var prefsBookmarksNewTab = true
    // Go's prefs addressSiteOnly: the pill shows only the site's name at rest, not the whole address.
    private var siteOnly = false
    // Go's prefs suggestionsFromTop: over a bar at the foot the suggestions go from the screen's top down.
    private var suggestionsFromTop = false
    private var snapshotted = false
    private var shown = false
    private var palette = Palette(null)
    // The palette the suggestions, or the Tabs page's rows, were last made in.
    private var rowsPalette = palette

    // The shell's own: what is open over the page, '' for nothing, 'switcher' or 'menu'; the
    // workspace new tabs open in and the switcher shows; whether the address is being edited.
    private var sheet = ""
    private var workspace = ""
    private var editing = false
    // Whether the phone's soft keyboard is up, as the window said: the bars under the page step
    // aside meanwhile, but for the shell's own field that has it (docs/design-system.md).
    private var keyboardUp = false
    // The tab last made active, so each change of it is seen once.
    private var lastActive = 0L
    private var lastLayout = ""
    // The tab the last layout sent shows: the only one the shell may give the keyboard.
    private var layoutShows = 0L
    private var backCloses = false
    // The id of the last suggest sent: only its answer is listed.
    private var asked = 0
    // Go's answer the list shows, and its row the field completes to, null for none.
    private var answered = JSONArray()
    // The ask it answers: typing on asks again.
    private var answeredAsk = 0
    private var completing: JSONObject? = null
    // What the field held before the last change, whether that change took letters away, and the
    // addresses a Backspace has declined, until the field is emptied or left.
    private var typedBefore = ""
    private var deleted = false
    private val declined = HashSet<String>()
    // What to do with Go's word on what Paste and go would open, while one is waited for; the
    // person asked for a new tab, whose address takes the keyboard as it shows.
    private var pasted: ((JSONObject?, Boolean) -> Unit)? = null
    private var wanted = false
    // The last run's crash, "" when there was none or its notice was dismissed.
    private var crashLog = ""
    // The dialogs pages wait on, oldest first; the profile's downloads, newest first; the
    // active tab's search while its find bar is open; the tab whose page fills the screen.
    private var dialogs = listOf<JSONObject>()
    private var downloads = listOf<JSONObject>()
    // The profile's bookmarks and folders, Go's flat list; the bookmark whose sheet Go asked
    // for once the menu's Bookmark bookmarked the page, {id, new}.
    private var bookmarks = listOf<JSONObject>()
    private var marked: JSONObject? = null
    // The questions sites wait on, Go's permissionPrompts, one a tab at most; and the one
    // whose sheet is open, until it is answered.
    private var prompts = listOf<JSONObject>()
    private var asking: JSONObject? = null
    private var find: JSONObject? = null
    private var pageFullScreen = 0L
    // The installed app whose page shows, which is in no list of tabs, and has the window to
    // itself: no bar of ours but appBar's on another site (docs/web-apps.md).
    private var webApp: JSONObject? = null
    // The page dialog shown, by its id, so a dialog is drawn once and answered once.
    private var dialogShown: View? = null
    private var dialogShownId: Any? = null
    // What a long press in the page was on, for the "link" sheet; the group whose sheet is
    // open, and whether it opens asking to close it; the tab whose card menu is open.
    private var pressed: JSONObject? = null
    private var sheetGroup = ""
    private var cardTab = 0L
    // Where the card's menu was opened from: the switcher, which it goes back to, or the strip.
    private var cardFrom = "switcher"
    // What a hold gave (docs/shells.md, What a hold gives): the sheet's name, the sheet it
    // goes back to once done, and what fills it.
    private var heldName = ""
    private var heldBack = ""
    private var heldFill: (Sheet) -> Unit = {}
    // The address field was held: the focus the press gives it after is not an edit.
    private var addressHeld = false
    // The bars while the page scrolls down: away, sliding off the screen, then gone, their
    // room given to the page in one step, so the page is resized once and not every frame.
    // Back with the page scrolling up, another tab, the address or a sheet.
    private var away = false
    private var gone = false
    private val slide = Motion.ms(context)

    private val toolbar = Toolbar(context)
    private val pill = Pill(context)
    // The lock, or a warning on plain http, before the host at rest.
    private val mark = IconView(context, "", 0, 16f)
    private val address = AddressField(context)
    private val status = TextView(context)
    // The hairline after Not secure or Dangerous at the pill's start, parting the words from the host.
    private val statusRule = View(context)
    private val clear = IconButton(context, "close", "Clear")
    private val progress = View(context)
    private val count = CountButton(context)
    // A swipe sideways's next tab name, coming into the pill; pull to reload's chip.
    private val incoming = TextView(context)
    private val pullChip = PullChip(context)
    private val menu = IconButton(context, "more", "Menu")
    // + for a new tab, between the pill and the count, filled with the accent on the Tabs page.
    // It goes while the address or the Tabs page's field is typed in, giving it its width.
    private val plus = IconButton(context, "plus", "New tab")
    private val suggestions = LinearLayout(context)
    // Over a new tab, which has no page yet: its sites, closed tabs and bookmarks (NewTab.kt).
    private val newTabPage: NewTab = NewTab(context, NewTabActions())
    private val behind: Behind = Behind(this, { send(it) }, { draw() }, { report() })
    private val scenery: Background = Background(newTabPage, behind, { newTabPage.cardAt() }, { send(it) }, { draw() })
    // The new tab whose page was last drawn, so a new one starts at its top folder and asks afresh.
    private var newTabShown = 0L
    // Whether the switcher was open when last drawn: tabs may have closed in it.
    private var wasOnTabs = false
    // A new tab left by reopening a closed tab in its place: closed once the reopened one shows.
    private var leaving = 0L
    private val switcher = Switcher(context, SwitcherActions())
    private val strip = Strip(context, StripActions())
    private val appBar = AppBar(context) { send(JSONObject().put("t", "webAppReturn")) }
    private val crashBar = CrashBar(context, { send(JSONObject().put("t", "dismissCrash")) }) { send(JSONObject().put("t", "crashDetails")) }
    // Go's download news, said over the foot of the page; it puts itself away after the
    // time the news gives.
    private val downloadBar: DownloadBar = DownloadBar(context, { m, action -> downloadAct(m, action) }, { hideNews() }) { holding ->
        newsHeld = holding
        removeCallbacks(newsTimer)
        if (!holding) downloadBar.news?.let { postDelayed(newsTimer, it.optLong("lasts", 2000)) }
    }
    // A finger is on the bar: it stays until it lifts.
    private var newsHeld = false
    private val newsTimer = Runnable { hideNews() }

    // One of our tabs (its page is set, as settings is): its title in the pill's place and a
    // close, with no address to type in (rule 19).
    private val ours = LinearLayout(context)
    private val oursTitle = TextView(context)
    private val oursClose = IconButton(context, "close", "Close")
    // On the Tabs page the pill is a field that filters its cards and, with two rows beside it,
    // opens what is typed in a new tab (the web shell's TabsField.svelte).
    private val tabsRow = LinearLayout(context)
    private val tabsGlass = IconView(context, "search", 0, 18f)
    private val tabsField = EditText(context)
    private val tabsClear = IconButton(context, "close", "Clear search")
    private var tabsTyping = false
    // The field was held: the focus the press gives it after is not typing.
    private var tabsHeld = false
    // The two rows, Go's for the text tabsAnswers, asked for as tabsAsked.
    private var tabsRows = listOf<JSONObject>()
    private var tabsAnswers = ""
    private var tabsAsked = 0
    private val findBar = FindBar(context, { send(it) }) { focusPage() }
    // Where a page's dialog goes, over everything, sheets and bars too: the page waits on it.
    private val dialogLayer = FrameLayout(context)
    private val notice = PageNotice(context, act = { action ->
        send(JSONObject().put("t", "noticeAction").put("id", active).put("action", action))
        if (action != "back") focusPage()
    }, viewCertificate = { open("certificate") })
    // The bars: the address bar on top, when the setting has it there; and at the foot the
    // crash notice, the group strip, and the address bar.
    private val topStack = LinearLayout(context)
    private val bottomStack = LinearLayout(context)
    // Where a sheet goes, over everything.
    private val sheets = FrameLayout(context)

    init {
        setWillNotDraw(true)

        toolbar.setPadding(dp(8), 0, dp(4), 0)

        address.apply {
            background = null
            setSingleLine(true)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
            setPadding(dp(14), 0, dp(8), 0)
            gravity = Gravity.CENTER_VERTICAL
            hint = "Search or type an address"
            contentDescription = "Address"
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
            imeOptions = EditorInfo.IME_ACTION_GO or EditorInfo.IME_FLAG_NO_EXTRACT_UI
            setOnFocusChangeListener { _, has ->
                when {
                    has && addressHeld -> post { clearFocus() }
                    has -> begin()
                    else -> end()
                }
            }
            addTextChangedListener(object : TextWatcher {
                override fun beforeTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) {}
                override fun onTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) {}
                override fun afterTextChanged(s: Editable?) { if (editing) { scenery.typed(); typed() } }
            })
        }
        // The word is never cut: the host before it gives way.
        status.apply {
            setSingleLine(true)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 12f)
            setPadding(0, 0, dp(14), 0)
            visibility = GONE
        }
        clear.iconSize = 18f
        clear.visibility = GONE
        onEnter(address) { enter() }
        address.onTake = {
            address.setText(address.text.toString() + address.completion)
            address.setSelection(address.text.length)
        }
        // The caret has left the text's end or come back to it: the list's first row follows.
        address.onDrawn = { post { if (editing) suggest(answered) } }
        clear.setOnClickListener { address.setText(""); address.requestFocus() }
        val pillRow = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            addView(mark, LinearLayout.LayoutParams(dp(16), dp(16)).apply { marginStart = dp(12); marginEnd = -dp(6) })
            addView(address, LinearLayout.LayoutParams(0, LayoutParams.MATCH_PARENT, 1f))
            addView(status, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
            addView(clear, LinearLayout.LayoutParams(dp(48), dp(48)))
        }
        pill.addView(pillRow, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        ours.orientation = LinearLayout.HORIZONTAL
        ours.gravity = Gravity.CENTER_VERTICAL
        ours.setPadding(dp(14), 0, dp(0), 0)
        ours.visibility = GONE
        oursTitle.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
        oursTitle.typeface = android.graphics.Typeface.create("sans-serif-medium", android.graphics.Typeface.NORMAL)
        oursTitle.setSingleLine(true)
        oursTitle.ellipsize = android.text.TextUtils.TruncateAt.END
        // Its × on a round chip, 3dp inside the pill all round, so it is seen at a glance.
        oursClose.iconSize = 22f
        oursClose.plateRing = 17f
        oursClose.ring = 17f
        oursClose.shift = 4f
        ours.setOnLongClickListener { holdBar(); true }
        oursClose.setOnLongClickListener { holdBar(); true }
        oursClose.setOnClickListener { activeTab()?.let { closeTabs(listOf(it.getLong("id"))) } }
        ours.addView(oursTitle, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        ours.addView(oursClose, LinearLayout.LayoutParams(dp(48), dp(48)))
        pill.addView(ours, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        makeTabsRow()
        pill.addView(tabsRow, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        incoming.setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
        incoming.typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
        incoming.setSingleLine(true)
        incoming.ellipsize = android.text.TextUtils.TruncateAt.END
        incoming.gravity = Gravity.CENTER_VERTICAL
        incoming.setPadding(dp(14), 0, dp(14), 0)
        incoming.visibility = INVISIBLE
        incoming.importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        // As wide as its name, up to the pill's: as wide as the pill, its name at its start
        // was off the pill's left until the swipe had gone the pill's whole width.
        pill.addView(incoming, LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.MATCH_PARENT))
        pill.addView(progress, LayoutParams(0, dp(2), Gravity.BOTTOM or Gravity.START).apply { bottomMargin = dp(4) })
        pill.clipToOutline = true
        // The pill is 40dp; the field in it and its Clear reach the bar's 48dp, as the web
        // shell's do, so every target is Android's least.
        toolbar.addView(pill, LinearLayout.LayoutParams(0, dp(48), 1f).apply { marginEnd = dp(4) })
        count.setOnClickListener { open(if (sheet == "switcher") "" else "switcher") }
        count.setOnLongClickListener { holdCount(); true }
        // Held at rest, the field gives its own sheet, not the system's selection.
        address.setOnTouchListener { _, e ->
            if (e.actionMasked == MotionEvent.ACTION_DOWN) addressHeld = false
            false
        }
        address.setOnLongClickListener {
            if (editing) return@setOnLongClickListener false
            addressHeld = true
            holdBar()
            true
        }
        downloadBar.onName = { m ->
            if (m.optString("state") == "done") downloadAct(m, "open")
            else {
                hideNews()
                send(JSONObject().put("t", "run").put("text", "downloads.show"))
            }
        }
        menu.setOnClickListener { open(if (sheet == "menu") "" else "menu") }
        plus.setOnClickListener { newTab(0) }
        toolbar.addView(plus, LinearLayout.LayoutParams(dp(48), dp(48)))
        toolbar.addView(count, LinearLayout.LayoutParams(dp(48), dp(48)))
        toolbar.addView(menu, LinearLayout.LayoutParams(dp(48), dp(48)))

        suggestions.orientation = LinearLayout.VERTICAL
        suggestions.visibility = GONE
        suggestions.isClickable = true
        switcher.visibility = GONE

        notice.visibility = GONE
        strip.visibility = GONE
        crashBar.visibility = GONE
        topStack.orientation = LinearLayout.VERTICAL
        bottomStack.orientation = LinearLayout.VERTICAL
        bottomStack.addView(crashBar, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48) + 1))
        bottomStack.addView(strip, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48) + 1))
        bottomStack.addView(findBar, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48) + 1))
        bottomStack.addView(toolbar, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48) + 1))

        // In drawing order: the switcher over the group strip, which it hides as the web
        // shell's does, but not over the address bar, which it leaves room for.
        addView(notice, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        newTabPage.visibility = GONE
        addView(newTabPage, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        // Under the bar on top, so it comes from beneath it.
        pullChip.visibility = INVISIBLE
        pullChip.importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO
        addView(pullChip, LayoutParams(dp(32), dp(32), Gravity.TOP or Gravity.CENTER_HORIZONTAL))
        addView(topStack, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.TOP))
        addView(bottomStack, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.BOTTOM))
        appBar.visibility = GONE
        addView(appBar, LayoutParams(LayoutParams.MATCH_PARENT, dp(48) + 1, Gravity.TOP))
        addView(switcher, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        addView(suggestions, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        addView(downloadBar, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT, Gravity.BOTTOM).apply {
            leftMargin = dp(8)
            rightMargin = dp(8)
        })
        addView(sheets, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        addView(dialogLayer, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        findBar.visibility = GONE
    }

    override fun onSizeChanged(w: Int, h: Int, oldW: Int, oldH: Int) {
        super.onSizeChanged(w, h, oldW, oldH)
        post { behind.draw() }
    }

    override fun onAttachedToWindow() {
        super.onAttachedToWindow()
        if (!snapshotted) send(JSONObject().put("t", "ready"))
    }

    // MARK: Go to the shell

    override fun receive(json: String) {
        val m = JSONObject(json)
        SiteNames.learn(m)
        when (m.optString("t")) {
            "snapshot" -> {
                take(m)
                snapshotted = true
                ask()
                draw()
                askLeaving(m.optJSONObject("leaving"))
                askExtension()
            }
            // A site's question, come or gone; and another tab made active, whose own shows.
            "permissionPrompts" -> {
                take(m)
                ask()
            }
            "tabs" -> {
                take(m)
                // A group's sheet goes with its group.
                if (sheet == "group" && groups.none { it.getString("id") == sheetGroup }) open("")
                ask()
                draw()
            }
            "theme", "windowColor", "addressBarPosition", "workspaces", "update", "crashLog",
            "dialogs", "bookmarks", "find", "pageFullScreen", "prefs", "webApp" -> {
                take(m)
                draw()
            }
            // Only the menu's Downloads tile reads the list, as the menu opens: a running
            // download's every step drawing the shell again kept Android's tree from ever
            // settling, so uiautomator, and a screen reader, read nothing while one ran.
            "downloads" -> {
                take(m)
                noteDownloads()
            }
            "history" -> showHistory(m)
            "tab" -> {
                val tab = m.getJSONObject("tab")
                val id = tab.getLong("id")
                tabs = tabs.map { if (it.getLong("id") == id) tab else it }
                draw()
            }
            "focusAddressBar" -> {
                open("")
                bars(true)
                focusAddress()
            }
            "scroll" -> {
                if (m.optLong("tab") == active && sheet.isEmpty() && !editing && !finding() && webApp == null) bars(m.optString("direction") != "down")
            }
            // The find key, or Find in page from the menu: the bar shows with the keyboard in it.
            "focusFind" -> {
                open("")
                bars(true)
                // Go's search may come after this: the bar takes the keyboard once it shows.
                findFocus = true
                draw()
            }
            // Go's menu for a long press on a link or an image, or null once it has gone. The
            // same menu again brings its image's picture: the sheet takes it where it is, and a
            // sheet closed stays closed. One held as a site's question came up opens nothing, as
            // it would dismiss the question.
            "contextMenu" -> m.optJSONObject("contextMenu")?.let { menu ->
                val again = menu.optInt("id") == pressed?.optInt("id")
                if (sheet == "ask") send(JSONObject().put("t", "contextMenuClose").put("id", menu.optInt("id")))
                else if (menu.optLong("tab") == active && (!again || sheet == "link")) {
                    pressed = menu
                    open("link")
                }
            }
            // The star's panel, once the menu's Bookmark has bookmarked the page: it takes the
            // menu's place, as on the web shell.
            "bookmarkPanel" -> m.optJSONObject("bookmarkPanel")?.let {
                marked = it
                open("bookmark")
            }
            "leaving" -> askLeaving(m.optJSONObject("leaving"))
            "extensions" -> {
                take(m)
                askExtension()
                if (sheet == "extensions") open("extensions", again = true)
            }
            "openFolderAsk" -> m.optJSONObject("openFolderAsk")?.let { askOpenFolder(it) }
            "downloadNews" -> news(m)
            "siteTiles" -> SiteTiles.take(m)
            "background" -> { scenery.take(m); behind.take(m) }
            "backgroundChoices" -> scenery.takeChoices(m)
            "backgroundMoves" -> scenery.takeMoves(m)
            // Settings' Background, over the new tab Go has just opened for it.
            "chooseBackground" -> chooseBackground()
            "pasteTarget" -> {
                val then = pasted
                pasted = null
                then?.invoke(m.optJSONObject("row"), m.optBoolean("unread"))
            }
            "suggestions" -> if (m.optInt("id") == tabsAsked && sheet == "switcher") {
                tabsAnswer(m.optJSONArray("items") ?: JSONArray())
            } else if (!newTabPage.answer(m.optInt("id"), m.optJSONArray("items") ?: JSONArray()) && m.optInt("id") == asked && editing) {
                answer(m.optJSONArray("items") ?: JSONArray())
            }
            // The phone's back key, while the shell said it closes something: the sheet open,
            // or the editing.
            "keyboard" -> {
                keyboardUp = m.optBoolean("on")
                draw()
                report()
            }
            "backKey" -> when {
                leavingShown != null -> leavingShown!!.end(false)
                confirmShown != null -> confirmShown!!.end(false)
                dialogShown != null -> answerNo()
                sheet.isNotEmpty() -> open("")
                finding() -> findBar.close()
                else -> leave()
            }
            "paint" -> send(JSONObject().put("t", "timeline").put("kind", "end").put("name", m.optString("span")))
        }
    }

    // The engine's focus_shell: the shell takes the window's keyboard from the page. Which of
    // its fields has it is the shell's to say (the address, the find bar, a dialog's field), so
    // with none of them asking it is the shell itself, and no keyboard comes up: a page's
    // confirm must leave the back key to the shell.
    override fun focus() {
        if (findFocus() != null) return
        isFocusableInTouchMode = true
        requestFocus()
        (context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager).hideSoftInputFromWindow(windowToken, 0)
    }

    // The keyboard for the address, once the shell is on screen: chosen in settings, it is made
    // while settings is still in front of it, and its address would bring the keyboard up over
    // settings. It takes the keyboard when settings closes.
    private fun focusAddress() {
        if (isShown) address.requestFocus() else focusWhenShown = true
    }

    private var focusWhenShown = false

    override fun onVisibilityChanged(changed: View, visibility: Int) {
        super.onVisibilityChanged(changed, visibility)
        if (isShown && focusWhenShown) {
            focusWhenShown = false
            address.requestFocus()
        }
    }

    private fun take(m: JSONObject) {
        fun list(name: String) = m.optJSONArray(name)?.let { a -> List(a.length()) { a.getJSONObject(it) } }
        // A tab's favicon comes in the snapshot and its own tab message, not in tabs: each tab
        // keeps the one it had, by id.
        list("tabs")?.let { fresh ->
            val had = tabs.associateBy { it.getLong("id") }
            for (t in fresh) {
                if (!t.has("favicon")) had[t.getLong("id")]?.optString("favicon")?.let { t.put("favicon", it) }
            }
            tabs = fresh
        }
        if (m.has("active")) active = m.getLong("active")
        list("groups")?.let { groups = it }
        list("workspaces")?.let { workspaces = it }
        if (m.has("update")) update = m.optJSONObject("update")
        if (m.has("extensions")) extensions = m.optJSONObject("extensions")
        m.optJSONObject("tones")?.let { tones = it }
        if (m.has("theme")) theme = m.getString("theme")
        if (m.has("addressBarPosition")) addressBarPosition = m.getString("addressBarPosition")
        m.optJSONObject("prefs")?.let { p ->
            fit = p.optString("density").takeIf { it == "tiles" || it == "list" } ?: "compact"
            switcherView = if (p.optString("switcherView") == "grid") "grid" else "list"
            prefsBookmarksNewTab = p.optBoolean("bookmarksNewTab", true)
            siteOnly = p.optBoolean("addressSiteOnly")
            suggestionsFromTop = p.optBoolean("suggestionsFromTop")
            p.optJSONObject("background")?.let { scenery.choice = it }
        }
        if (m.has("crashLog")) crashLog = m.optString("crashLog")
        list("dialogs")?.let { dialogs = it }
        list("downloads")?.let { downloads = it }
        list("bookmarks")?.let { bookmarks = it }
        list("permissionPrompts")?.let { prompts = it }
        if (m.has("find")) find = m.optJSONObject("find")
        if (m.has("pageFullScreen")) pageFullScreen = m.optLong("pageFullScreen")
        if (m.has("webApp")) webApp = m.optJSONObject("webApp")
    }

    private fun activeTab(): JSONObject? =
        webApp?.optJSONObject("tab")?.takeIf { it.getLong("id") == active } ?: tabs.firstOrNull { it.getLong("id") == active }

    // MARK: Drawing

    private fun draw() {
        palette = Palette(tones?.optJSONObject(if (dark()) "dark" else "light"), tones?.optJSONArray("hues"), dark())
        SiteTiles.ask = { hosts, dark -> send(JSONObject().put("t", "siteTiles").put("hosts", JSONArray(hosts)).put("on", dark)) }
        SiteTiles.use(dark())
        val tab = activeTab()
        val url = tab?.optString("url") ?: ""
        // A document goes by its file's name: its address here is the store's, content://….
        val atRest = if (tab?.optBoolean("document") == true) tab.optString("title") else host(url)
        if (!editing && address.text.toString() != atRest) address.setText(atRest)
        address.atRest = !editing
        address.parts = SiteNames.parts(url, siteOnly)
        val page = tab?.optString("page") ?: ""
        if (page.isNotEmpty() && editing) leave()
        // While the switcher is open the bar is the Tabs page's: its own field in the pill, New
        // tab filled, the count pressed to go back to the tab, and ⋯ (docs/ux-guide.md, The phone).
        val onTabs = sheet == "switcher"
        ours.visibility = if (page.isNotEmpty() && !onTabs) VISIBLE else GONE
        tabsRow.visibility = if (onTabs) VISIBLE else GONE
        plus.visibility = if (editing || tabsTyping) GONE else VISIBLE
        // A tab with nothing in it shows the new tab page, behind what is typed in the address.
        val blank = tab != null && url.isEmpty() && page.isEmpty() && !tab.optBoolean("loading") && !full() && webApp == null
        if (blank && newTabShown != tab!!.getLong("id")) {
            newTabShown = tab.getLong("id")
            newTabPage.reset()
            newTabPage.ask()
        } else if (blank && wasOnTabs && !onTabs) newTabPage.ask()
        wasOnTabs = onTabs
        if (!blank) newTabShown = 0L
        newTabPage.visibility = if (blank) VISIBLE else GONE
        scenery.dark = dark()
        val choosing = sheet == "held" && heldName == "Background"
        if (newTabPage.choosing != choosing) {
            newTabPage.choosing = choosing
            if (!choosing) scenery.tryOut(null)
        }
        newTabPage.scene = scenery.on
        if (blank) newTabPage.show(palette, fit, bookmarks, prefsBookmarksNewTab, downloadNote())
        // The tab left for a closed one reopened, once that one is the active tab.
        if (leaving != 0L && active != leaving) {
            if (tabs.any { it.getLong("id") == leaving && it.optString("url").isEmpty() }) send(JSONObject().put("t", "closeTab").put("id", leaving))
            leaving = 0L
        }
        (pill.getChildAt(0)).visibility = if (page.isNotEmpty() || onTabs) GONE else VISIBLE
        if (page.isNotEmpty()) {
            val title = tab!!.optString("title")
            oursTitle.text = title
            asButton(oursClose, "Close $title")
        }
        val state = when {
            tab == null -> ""
            tab.optBoolean("blocked") -> "Blocked"
            tab.optBoolean("crashed") -> "Crashed"
            // A site the dangerous sites' lists name, refused or opened anyway, a page refused
            // for its bad certificate, or one whose connection isn't secure: said in words, as
            // the web shells' siteMark says it. A refused page failed at nothing, so never Failed.
            tab.optJSONObject("danger") != null -> "Dangerous"
            tab.optJSONObject("notice")?.optString("kind") == "certificate" -> "Not secure"
            tab.optString("error").isNotEmpty() -> "Failed"
            tab.optString("connection").let { it.isNotEmpty() && it != "secure" } -> "Not secure"
            else -> ""
        }
        status.text = state
        status.visibility = if (state.isNotEmpty() && !editing) VISIBLE else GONE
        // The lock, or a warning on plain http; and the warning beside Failed, Crashed,
        // Blocked, Dangerous or Not secure, never the lock.
        val secure = when {
            state.isNotEmpty() -> "warn"
            url.startsWith("https:") -> "lock"
            url.startsWith("http:") -> "warn"
            else -> ""
        }
        mark.visibility = if (secure.isNotEmpty() && !editing) VISIBLE else GONE
        mark.icon = secure
        // Dangerous or Not secure: the warning in --danger, so the pill's start says it before
        // the host, and the address's name says it first to TalkBack, as the web shells' do.
        val marked = state == "Dangerous" || state == "Not secure"
        mark.color = if (marked) palette.danger else palette.icon
        // Only a danger in --danger: Failed, Crashed or Blocked is the page's state, muted.
        status.setTextColor(if (marked) palette.danger else palette.muted)
        // Not secure or Dangerous at the pill's start, after the warning, in medium, a hairline
        // then the host, as the web shells' site mark is; Failed, Crashed or Blocked at its end.
        val row = status.parent as LinearLayout
        val first = marked && !editing
        if ((row.indexOfChild(status) < row.indexOfChild(address)) != first) {
            row.removeView(status)
            row.removeView(statusRule)
            if (first) {
                row.addView(status, row.indexOfChild(address), LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
                // The field's own 14dp start padding is the room after the hairline, as the web
                // site mark's 8px and its field's start make about the same. The hairline is 1dp
                // rounded down, as the web rounds its 1px border: dp(1) would make 3px of 2.6.
                row.addView(statusRule, row.indexOfChild(address), LinearLayout.LayoutParams(dpf(1).toInt(), dp(16)))
            } else {
                row.addView(status, row.indexOfChild(address) + 1, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT))
            }
            status.setPadding(if (first) dp(10) else 0, 0, if (first) dp(8) else dp(14), 0)
            status.typeface = if (first) Typeface.create("sans-serif-medium", Typeface.NORMAL) else Typeface.DEFAULT
        }
        statusRule.setBackgroundColor(palette.line)
        statusRule.visibility = status.visibility
        address.contentDescription = if (marked) "Address, $state, ${hostOf(url)}" else "Address"
        clear.visibility = if (editing && address.text.isNotEmpty()) VISIBLE else GONE
        val loading = tab?.optBoolean("loading") == true && !editing && !onTabs
        progress.visibility = if (loading) VISIBLE else GONE
        if (loading) {
            val fraction = maxOf(tab!!.optDouble("progress", 0.0), 0.05)
            progress.layoutParams = (progress.layoutParams as LayoutParams).apply { width = (pill.width * fraction).toInt() }
        }
        count.count = tabs.size
        count.isSelected = sheet == "switcher" || lit == "up"
        count.invalidate()
        if (switching != 0 && active != switchedFrom) switched()
        paint()
        val group = activeGroup()
        strip.visibility = if (group != null) VISIBLE else GONE
        if (group != null) {
            strip.show(if (behind.on) palette.onBars() else palette, group, Switcher.memberTabs(group, tabs), active)
            behind.paint(strip, palette)
        }
        crashBar.visibility = if (crashLog.isNotEmpty()) VISIBLE else GONE
        if (crashLog.isNotEmpty()) crashBar.show(palette, crashLog)
        // A page in full screen, the shown tab's: the shell draws nothing over it, and a sheet
        // or the address being edited ends as it starts. Go ends it on the back key.
        if (full()) {
            if (sheet.isNotEmpty()) { sheet = ""; sheets.removeAllViews(); switcher.visibility = GONE }
            if (editing) { address.clearFocus(); end() }
        }
        val app = webApp
        if (app != null && editing) { address.clearFocus(); end() }
        topStack.visibility = if (full() || gone || app != null) INVISIBLE else VISIBLE
        bottomStack.visibility = if (full() || gone || aside() || app != null) INVISIBLE else VISIBLE
        appBar.visibility = if (away(app) && !full()) VISIBLE else GONE
        if (app != null && tab != null && away(app)) appBar.show(palette, tab, app.optString("name"))
        // The find bar in the toolbar's place while the shown tab's search is open.
        val finding = finding()
        if (finding) findBar.show(palette, find!!)
        if (finding != (findBar.visibility == VISIBLE)) {
            findBar.visibility = if (finding) VISIBLE else GONE
            toolbar.visibility = if (finding) GONE else VISIBLE
        }
        if (finding && findFocus) {
            findFocus = false
            findBar.focus()
        }
        showDialog()
        // Go's notice, over a page that has nothing to show.
        val said = if (full()) null else tab?.optJSONObject("notice")
        notice.visibility = if (said != null) VISIBLE else GONE
        if (said != null) notice.show(palette, said, tab?.optJSONObject("certificate") != null, "$active $url")
        // The certificate's sheet shows only over its notice: gone with it, or with the tab.
        if (sheet == "certificate" && (said?.optString("kind") != "certificate" || tab?.optJSONObject("certificate") == null)) {
            open("")
            return
        }
        if (newsHidden()) hideNews()
        placeBar()
        if (sheet == "switcher") {
            switcher.show(palette, tabs, active, groups, workspaces, workspace, switcherView == "list", tabsField.text.toString())
        }
        // A page that starts loading in the active tab brings the bars back, as Chrome's do.
        val now = if (tab?.optBoolean("loading") == true) url else ""
        if (now.isNotEmpty() && now != loadingUrl) bars(true)
        loadingUrl = now
        activated()
        report()
    }

    // Whether focusFind came, so the find bar takes the keyboard as soon as it shows.
    private var findFocus = false

    private fun finding() = find != null && find!!.optLong("tab") == active && active != 0L

    // The bars under the page give their room to the keyboard's: to a dialog, or a page's field.
    private fun aside() = keyboardUp && !editing && !tabsTyping && !finding()

    private fun full() = pageFullScreen != 0L && pageFullScreen == active

    private fun away(app: JSONObject?) = app?.optBoolean("away") == true

    // The back key's way out of the dialog shown: no.
    private fun answerNo() {
        (dialogShown as? PageDialog)?.answer(false)
        (dialogShown as? ComputerSheet)?.answer(false)
    }

    // The shown tab's page dialog, the oldest it waits on: another tab's waits until it shows.
    // A computer's passkey request is no tab's, and shows over any.
    private fun showDialog() {
        val d = dialogs.firstOrNull { it.optBoolean("sheet") } ?: dialogs.firstOrNull { it.optLong("tab") == active }
        // A passkey request is one dialog whose step changes: each step is drawn anew.
        val shownId = d?.let { "${it.opt("id")}:${it.optJSONObject("passkey")?.optInt("seq") ?: 0}" }
        if (shownId == dialogShownId && (d == null) == (dialogShown == null)) return
        dialogShownId = shownId
        val sheetUp = dialogShown as? ComputerSheet
        if (d?.optBoolean("sheet") == true) {
            if (editing) leave()
            // Its next step goes into the sheet that is up.
            val v = sheetUp ?: ComputerSheet(context, palette) { send(it) }
            if (sheetUp == null) {
                dialogLayer.removeAllViews()
                dialogLayer.addView(v, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
                dialogShown = v
                send(JSONObject().put("t", "focusShell"))
            }
            v.show(d)
            backClosesNow()
            return
        }
        dialogLayer.removeAllViews()
        dialogShown = null
        if (sheetUp != null && d == null) focusPage()
        if (d != null) {
            if (editing) leave()
            val v = PageDialog(context, palette, d, { send(it) }) { focusPage() }
            dialogShown = v
            dialogLayer.addView(v, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        }
        backClosesNow()
    }

    // The address the active tab was last seen loading, so each new load is seen once.
    private var loadingUrl = ""

    private fun activeGroup() = groups.firstOrNull { Switcher.inGroup(it, active) }

    // The bars slide away while the page scrolls down, then give their room to the page.
    private fun bars(show: Boolean) {
        if (show != away) return
        val stacks = listOf(topStack, bottomStack)
        if (show) {
            away = false
            gone = false
            if (!full() && webApp == null) {
                topStack.visibility = VISIBLE
                if (!aside()) bottomStack.visibility = VISIBLE
            }
            report()
            for (s in stacks) s.animate().translationY(0f).setDuration(slide).setInterpolator(Motion.ease).start()
        } else {
            away = true
            topStack.animate().translationY(-topStack.height.toFloat()).setDuration(slide).setInterpolator(Motion.ease).start()
            bottomStack.animate().translationY(bottomStack.height.toFloat()).setDuration(slide).setInterpolator(Motion.ease).withEndAction {
                if (!away) return@withEndAction
                gone = true
                for (s in stacks) s.visibility = INVISIBLE
                report()
            }.start()
        }
    }

    private fun dark() = theme == "dark" || (theme == "system" &&
        (resources.configuration.uiMode and Configuration.UI_MODE_NIGHT_MASK) == Configuration.UI_MODE_NIGHT_YES)

    // The bar at the foot, or on top as the setting has it; the switcher and the suggestions
    // between it and the page's other edge.
    private fun placeBar() {
        val top = addressBarPosition == "top"
        val home = if (top) topStack else bottomStack
        if (toolbar.parent !== home) {
            (toolbar.parent as? LinearLayout)?.removeView(toolbar)
            (findBar.parent as? LinearLayout)?.removeView(findBar)
            home.addView(toolbar, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48) + 1))
            home.addView(findBar, home.indexOfChild(toolbar), LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48) + 1))
        }
        findBar.lineOnTop = !top
        toolbar.lineOnTop = !top
        val h = heights()
        // The switcher between the bars, over the group strip; the suggestions against the
        // address bar; the notice over the page.
        (switcher.layoutParams as LayoutParams).apply {
            topMargin = h.top
            bottomMargin = h.bottom - h.strip
        }
        (suggestions.layoutParams as LayoutParams).apply {
            gravity = if (top) Gravity.TOP else Gravity.BOTTOM
            topMargin = if (top) h.top else 0
            bottomMargin = if (top) 0 else h.bottom
        }
        (notice.layoutParams as LayoutParams).apply {
            topMargin = h.top
            bottomMargin = h.bottom
        }
        (newTabPage.layoutParams as LayoutParams).apply {
            topMargin = h.top
            bottomMargin = h.bottom
        }
        (downloadBar.layoutParams as LayoutParams).bottomMargin = h.bottom + dp(8)
        requestLayout()
    }

    // The bars' heights in px, as they show: none while they are gone.
    private class Heights(val top: Int, val bottom: Int, val strip: Int)

    private fun heights(): Heights {
        val bar = dp(48) + 1
        webApp?.let { return Heights(if (away(it) && !full()) bar else 0, 0, 0) }
        if (gone || full()) return Heights(0, 0, 0)
        val top = addressBarPosition == "top"
        val strip = if (activeGroup() != null) bar else 0
        val crash = if (crashLog.isNotEmpty()) bar else 0
        if (aside()) return Heights(if (top) bar else 0, 0, 0)
        return Heights(if (top) bar else 0, (if (top) 0 else bar) + strip + crash, strip)
    }

    // A tab that becomes active with nothing in it shows the new tab page; one with a page
    // wants the page, once the layout shows it. A new tab the person asked for has the address
    // focused, the keyboard up, to type where to go; another, as at a start or once the last
    // tab closed, has the keyboard down, as the web Mobile shell's.
    private fun activated() {
        if (!snapshotted || active == lastActive) return
        lastActive = active
        bars(true)
        workspace = activeTab()?.optString("workspace") ?: ""
        pasted = null
        val asked = wanted
        wanted = false
        val id = active
        if (asked && activeTab()?.optString("url").isNullOrEmpty() && activeTab()?.optString("page").isNullOrEmpty()) {
            address.clearFocus()
            post { if (active == id) focusAddress() }
        } else if (activeTab()?.optString("url").isNullOrEmpty()) {
            focusWhenShown = false
            address.clearFocus()
            focus()
        } else {
            focusWhenShown = false
            address.clearFocus()
            post { focusPage() }
        }
    }

    // Go's tones, light or dark as the theme pref says, or the phone while it says system.
    private fun paint() {
        behind.paint(toolbar, palette)
        toolbar.line = palette.line
        // The 40dp surface inside the 48dp pill. An inset background pads its view by the
        // insets, which would shrink the field back to 40dp: the field keeps the whole 48.
        // A field being edited wears the accent ring, 1.5dp inside its edge, as the web shell's.
        val ring = if (editing || tabsTyping) dpf(1.5f).toInt() else 0
        pill.background = android.graphics.drawable.InsetDrawable(rounded(palette.surface, dpf(20), palette.accent, ring), 0, dp(4), 0, dp(4))
        pill.setPadding(0, 0, 0, 0)
        progress.setBackgroundColor(palette.accent)
        address.setTextColor(palette.text)
        address.setHintTextColor(palette.muted)
        address.muted = palette.muted
        address.wash = palette.accentSoft
        address.inAccent(palette)
        oursTitle.setTextColor(palette.text)
        for (b in listOf(plus, count, menu, clear, tabsClear)) {
            b.ink = if (behind.on && b !== clear && b !== tabsClear) palette.text else palette.icon
            b.press = palette.press
        }
        if (sheet == "switcher") plus.ink = palette.onAccent
        plus.plate = if (sheet == "switcher") palette.accentFill else android.graphics.Color.TRANSPARENT
        oursClose.ink = palette.text
        oursClose.plate = palette.press
        oursClose.press = palette.line
        tabsGlass.color = palette.muted
        tabsField.setTextColor(palette.text)
        tabsField.setHintTextColor(palette.muted)
        tabsField.inAccent(palette)
        suggestions.setBackgroundColor(palette.surface)
        // The rows keep the colours they were made in: new ones when the palette changes.
        if (!palette.sameAs(rowsPalette)) {
            rowsPalette = palette
            if (editing) suggest(answered) else if (tabsRows.isNotEmpty()) showTabsRows()
        }
    }

    override fun onConfigurationChanged(config: Configuration) {
        super.onConfigurationChanged(config)
        val was = palette
        draw()
        // A sheet has its colours from when it opened, so an open one is made again.
        val shown = sheets.getChildAt(sheets.childCount - 1) as? Sheet
        if (!palette.sameAs(was) && shown != null && !shown.busy) {
            open(sheet, again = true)
        }
    }

    // MARK: Download news

    // Go's news of a download (core/app/downloads.go), said by the bar for the time it gives,
    // held while pressed, with a phone's rules, as the web shell's: a start only while the
    // app is showing, an end while the app or the bar showing that download is, and nothing while a sheet is open, a page has the whole
    // screen, or the Downloads page shows. Its offer of notifications is told once shown.
    private fun news(m: JSONObject) {
        val shown = downloadBar.news?.optLong("id") == m.optLong("id")
        if (newsHidden()) return
        // Quiet news, its network going or back, only changes what a bar showing it says.
        if (m.optBoolean("quiet")) {
            if (shown) downloadBar.show(palette, m)
            return
        }
        val showing = windowVisibility == VISIBLE
        val state = m.optString("state")
        if (state == "gone" || (state == "progress" && !showing) || (state != "progress" && !shown && !showing)) {
            if (shown) hideNews()
            return
        }
        removeCallbacks(newsTimer)
        downloadBar.show(palette, m)
        if (!newsHeld) postDelayed(newsTimer, m.optLong("lasts", 2000))
        if (m.optBoolean("offer")) send(JSONObject().put("t", "notificationsOffered"))
    }

    private fun newsHidden() = sheet.isNotEmpty() || full() || activeTab()?.optString("page") == "downloads"

    private fun hideNews() {
        newsHeld = false
        removeCallbacks(newsTimer)
        if (downloadBar.visibility == VISIBLE) {
            downloadBar.hide()
            report()
        }
    }

    private fun downloadAct(m: JSONObject, action: String) {
        if (action == "allowNotifications") send(JSONObject().put("t", "allowNotifications"))
        else send(JSONObject().put("t", "downloadAction").put("id", m.optLong("id")).put("action", action))
        hideNews()
    }

    // Whether a finger is down in the shell, and whether its press is dropped until it lifts.
    private var pressing = false
    private var dropping = false

    // A site's question is the topmost: a message or a question of ours over it takes the press.
    private fun asksOnTop() = sheet == "ask" && dialogShown == null && confirmShown == null && leavingShown == null

    // The press under way as a site's question comes up was for what is under it now, which
    // would open as the finger lifts and dismiss the question: it ends here.
    private fun dropPress() {
        if (!pressing || dropping || !asksOnTop()) return
        dropping = true
        val now = android.os.SystemClock.uptimeMillis()
        val end = MotionEvent.obtain(now, now, MotionEvent.ACTION_CANCEL, 0f, 0f, 0)
        super.dispatchTouchEvent(end)
        end.recycle()
    }

    // A press anywhere in the shell but on the bar puts it away, as on the web shell.
    override fun dispatchTouchEvent(e: MotionEvent): Boolean {
        val action = e.actionMasked
        if (action == MotionEvent.ACTION_DOWN) {
            // Until it is laid out, a question takes no touch, and what is under it would.
            dropping = asksOnTop() && sheets.getChildAt(sheets.childCount - 1)?.isLaidOut == false
        }
        pressing = action != MotionEvent.ACTION_UP && action != MotionEvent.ACTION_CANCEL
        if (dropping) return true
        if (e.actionMasked == MotionEvent.ACTION_DOWN && downloadBar.visibility == VISIBLE) {
            val r = android.graphics.Rect()
            downloadBar.getHitRect(r)
            if (!r.contains(e.x.toInt(), e.y.toInt())) hideNews()
        }
        return super.dispatchTouchEvent(e)
    }

    // MARK: Sheets

    // Opens what is over the page, or closes it with "". The back key closes it first.
    // again: the sheet that is open already, made anew.
    private fun open(name: String, again: Boolean = false) {
        // A site's question closed with no answer, by the back key, a tap outside or another
        // sheet: Go hears it was dismissed, so the page isn't left waiting.
        if (sheet == "ask" && name != "ask") {
            asking?.let { answerAsk(it, "dismiss") }
            asking = null
        }
        sheet = name
        pasted = null
        if (name.isNotEmpty() && editing) leave()
        if (name != "switcher") endTabs()
        // A sheet's field with the keyboard, as the bookmark's name after its Enter: taking the
        // field away leaves the keyboard up, over nothing, with the bars aside for it.
        if (sheets.findFocus() != null) imm().hideSoftInputFromWindow(windowToken, 0)
        // Made anew, it comes over the one before, which goes once a screen reader has moved to
        // it: with neither up, the reader went to the page behind.
        val before = if (again) sheets.getChildAt(sheets.childCount - 1) as? Sheet else null
        for (i in sheets.childCount - 1 downTo 0) if (sheets.getChildAt(i) !== before) sheets.removeViewAt(i)
        switcher.visibility = if (name == "switcher") VISIBLE else GONE
        if (name == "switcher") workspace = activeTab()?.optString("workspace") ?: ""
        if (name.isNotEmpty()) bars(true)
        val made = when (name) {
            "menu" -> menuSheet()
            "extensions" -> extensionsSheet()
            "group" -> groupSheetView()
            "card" -> cardSheet()
            "link" -> linkSheetView()
            "held" -> Sheet(context, heldName, palette) { back(heldBack) }.also { heldFill(it) }
            "bookmark" -> bookmarkSheetView()
            "ask" -> askSheetView()
            "certificate" -> certificateSheetView()
            else -> null
        }
        if (before != null) (made as? Sheet)?.replaces(before) ?: sheets.removeView(before)
        if (made != null) sheets.addView(made, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        if (name == "ask" && !again) dropPress()
        backClosesNow()
        draw()
    }

    // A site's question about the active tab, Go's permission prompt, as a sheet with the
    // Mobile shell's words, choices and order (PermissionSheet.svelte): the camera, the
    // microphone and notifications (docs/daily-driver.md), a page starting several downloads
    // (docs/video-streams.md) or reaching the local network or this device
    // (docs/local-network.md); Android refusing the app what the site is allowed
    // (docs/media-permissions.md); and a download of a file the list has already ("Downloaded
    // already"). The page waits for the answer, so one this shell has no words for, on any tab,
    // is dismissed at once: the page hears no, and nothing is kept for the site.
    private fun ask() {
        prompts.filterNot { drawn(it) }.forEach { answerAsk(it, "dismiss") }
        val p = prompts.firstOrNull { it.optLong("tab") == active && drawn(it) }
        when {
            p != null && (sheet != "ask" || asking?.optLong("id") != p.optLong("id") || asking?.has("again") != p.has("again")) -> {
                asking = p
                open("ask")
            }
            p == null && sheet == "ask" -> {
                asking = null
                open("")
            }
        }
    }

    // What a site can ask for, by Go's kind, in the order the question says them, with
    // sdk/sites.js permissionAsk's words. The camera and the microphone are asked for
    // together, "use your camera and microphone". core/shells' tests hold this list to Go's
    // kinds and to the web shells' words.
    private val askKinds = linkedMapOf(
        "automatic-downloads" to "download several files",
        "camera" to "camera",
        "microphone" to "microphone",
        "geolocation" to "use your location",
        "notifications" to "show notifications",
        "clipboard-read" to "see the text and images you copy",
        "local-network" to "access other devices on your local network",
        "loopback-network" to "access other apps and services on this device",
    )

    private fun kindsOf(p: JSONObject): List<String> =
        p.optJSONArray("kinds")?.let { k -> (0 until k.length()).map { k.optString(it) } } ?: listOf()

    private fun drawn(p: JSONObject) = p.has("again") || kindsOf(p).let { k -> k.isNotEmpty() && k.all { it in askKinds } }

    private fun devices(kinds: List<String>) = listOf("camera", "microphone").filter { it in kinds }.joinToString(" and ")

    // What the site asks for, as the end of the sheet's question.
    private fun askWords(kinds: List<String>): String {
        if ("automatic-downloads" in kinds) return askKinds.getValue("automatic-downloads")
        val use = devices(kinds)
        val rest = askKinds.filterKeys { it in kinds && it != "camera" && it != "microphone" }.values
        return ((if (use.isEmpty()) listOf() else listOf("use your $use")) + rest).joinToString(" and ")
    }

    // The web shells' permissionGlyph.
    private fun askIcon(kinds: List<String>) = when {
        "camera" in kinds -> "camera"
        "microphone" in kinds -> "microphone"
        "geolocation" in kinds -> "location"
        "automatic-downloads" in kinds -> "download"
        "clipboard-read" in kinds -> "paste"
        "local-network" in kinds || "loopback-network" in kinds -> "network"
        else -> "bell"
    }

    private fun answerAsk(p: JSONObject, choice: String) =
        if (p.has("again")) send(JSONObject().put("t", "downloadAgain").put("id", p.optLong("id")).put("choice", choice))
        else send(JSONObject().put("t", "permissionAnswer").put("id", p.optInt("id")).put("choice", choice))

    private fun askSheetView(): View? {
        val p = asking ?: return null
        val again = p.optJSONObject("again")
        val kinds = kindsOf(p)
        val host = p.optString("origin").removePrefix("https://")
        val question: String
        val bold: Int
        val choices: List<Pair<String, String>>
        var icon = "download"
        var line = ""
        if (again != null) {
            val running = again.optBoolean("running")
            question = again.optString("name") + if (running) " is already downloading" else " is already downloaded"
            bold = question.length
            choices = listOf("Download again" to "again", if (running) "Show" to "show" else "Open" to "open")
        } else if (p.optString("os").isNotEmpty()) {
            // sdk/sites.js osTitle's and osLine's words, for Android.
            val alerts = "notifications" in kinds
            val off = p.optBoolean("osOff") // Location, off for the whole phone.
            val used = listOf("camera", "microphone", "geolocation").filter { it in kinds }.map { if (it == "geolocation") "location" else it }
            val it = if (used.size > 1) "them" else "it"
            question = if (off) "Location is off on this phone"
                else "Android hasn't let Project B " + if (alerts) "show notifications" else "use your " + used.joinToString(" and ")
            line = if (alerts) "So $host can't show them, though you've allowed it to. Turn them on in Project B's app settings."
                else "So $host can't use $it, though you've allowed $it. Turn $it on in " + if (off) "Android's settings." else "Project B's app settings."
            bold = question.length
            choices = listOf("Not now" to "dismiss", "Open settings" to "settings")
            icon = askIcon(kinds)
        } else {
            question = "$host wants to " + askWords(kinds)
            bold = host.length
            choices = if (p.optBoolean("once")) listOf("Block" to "block", "Always allow" to "allow", "Allow this time" to "once")
                else listOf("Block" to "block", "Allow" to "allow")
            icon = askIcon(kinds)
        }
        val s = Sheet(context, question, palette) { open("") }
        questionSheet(s, palette, question, bold, choices, icon, line) { choice ->
            answerAsk(p, choice)
            // Android's settings open over the sheet, which stays: Go takes the question away
            // once Android allows it, or Not now does.
            if (choice != "settings") {
                asking = null
                open("")
            }
        }
        return s
    }

    // A certificate notice's View certificate: the active tab's certificate, the one that
    // failed. Back, the sheet's close and the phone's back key all leave the notice.
    private fun certificateSheetView(): View? {
        val tab = activeTab() ?: return null
        val cert = tab.optJSONObject("certificate") ?: return null
        val s = Sheet(context, "Certificate", palette) { open("") }
        certificateSheet(s, palette, cert, hostOf(tab.optString("url")), back = { open("") }) { text ->
            send(JSONObject().put("t", "copyText").put("text", text))
        }
        return s
    }

    private fun backClosesNow() {
        val on = sheet.isNotEmpty() || editing || dialogShown != null || confirmShown != null || leavingShown != null || finding()
        if (on != backCloses) {
            backCloses = on
            send(JSONObject().put("t", "backCloses").put("on", on))
        }
    }

    // The ⋯ sheet: a row of the page's actions, Back and Forward, each greyed out while there
    // is nowhere to go, so the row keeps its places, Bookmark, Reload or Stop, New tab, and New
    // tab in group while the tab is in one; then a second row as the first (docs/design-system.md,
    // On a phone): History, Bookmarks, Downloads, with how many are running, Find and Print; then
    // Desktop site on a web page, checked while the page was loaded so; Save a copy and Open in
    // another app on a file open here; Scan QR code; then Workspaces, where new tabs open, while there are two or more, the update while one is
    // ready, and Settings. Each acts and closes the sheet, but Bookmark, which shows its star
    // filled on a bookmarked page: Go answers it with the star's panel, which takes the sheet's
    // place.
    private fun menuSheet(): View {
        // Settings is a tap away: Go starts its page out of sight now, so the tap shows it drawn.
        send(JSONObject().put("t", "menuOpened"))
        val s = Sheet(context, "Menu", palette) { open("") }
        val tab = activeTab()
        val group = groups.firstOrNull { Switcher.inGroup(it, active) }
        fun tileRow() = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            setPadding(dp(8), dp(4), dp(8), dp(8))
        }
        var actions = tileRow()
        fun action(icon: String, name: String, words: String, enabled: Boolean = true, filled: Boolean = false,
                   closes: Boolean = true, held: (() -> Unit)? = null, run: () -> Unit) {
            val b = LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                gravity = Gravity.CENTER_HORIZONTAL
                isClickable = enabled
                isEnabled = enabled
                setOnClickListener { run(); if (closes && sheet == "menu") open("") }
                if (held != null) setOnLongClickListener { held(); true }
                background = android.graphics.drawable.StateListDrawable().apply {
                    addState(intArrayOf(android.R.attr.state_pressed), rounded(palette.press, dpf(12)))
                }
            }
            asButton(b, name)
            val ink = if (enabled) palette.icon else Palette.alpha(palette.icon, 0.38f)
            b.addView(IconView(context, icon, if (filled) palette.accent else ink, filled = filled), LinearLayout.LayoutParams(dp(48), dp(40)))
            val wordsInk = when { filled -> palette.accent; enabled -> palette.muted; else -> Palette.alpha(palette.muted, 0.5f) }
            b.addView(label(context, 12f, wordsInk).apply { text = words; gravity = Gravity.CENTER })
            actions.addView(b, LinearLayout.LayoutParams(0, dp(64), 1f))
        }
        // A hold on Back or Forward lists the pages that way (holdHistory).
        action("back", "Back", "Back", tab?.optBoolean("canGoBack") == true, held = { holdHistory("back") }) { send(JSONObject().put("t", "back")) }
        action("forward", "Forward", "Forward", tab?.optBoolean("canGoForward") == true, held = { holdHistory("forward") }) { send(JSONObject().put("t", "forward")) }
        // The star bookmarks the page shown, into the folder last saved in, or finds its
        // bookmark: a web page's, not one of ours.
        val url = tab?.optString("url") ?: ""
        val web = Regex("^https?:").containsMatchIn(url) && tab?.optString("page").isNullOrEmpty()
        val starred = url.isNotEmpty() && bookmarks.any { it.optString("kind") == "bookmark" && it.optString("url") == url }
        action("star", if (starred) "Edit bookmark" else "Bookmark", if (starred) "Bookmarked" else "Bookmark", web, filled = starred, closes = false) {
            send(JSONObject().put("t", "bookmark").put("url", url).put("title", tab?.optString("title") ?: ""))
        }
        if (tab?.optBoolean("loading") == true) {
            action("stop", "Stop", "Stop") { send(JSONObject().put("t", "run").put("text", "nav.stop")) }
        } else {
            action("reload", "Reload", "Reload", !tab?.optString("url").isNullOrEmpty()) { send(JSONObject().put("t", "reload")) }
        }
        action("plus", "New Tab", "New tab") { newTab(0) }
        if (group != null) action("group", "New tab in group", "In group") { newTab(active) }
        s.content.addView(actions)
        s.content.addView(View(context).apply { setBackgroundColor(palette.line) }, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 1))
        // A file open here (docs/documents.md).
        val document = tab?.optBoolean("document") == true
        // The second row: short words under the icons, their whole names for TalkBack.
        actions = tileRow().apply { setPadding(dp(8), dp(8), dp(8), dp(8)) }
        val run = { action: String -> send(JSONObject().put("t", "run").put("text", action)) }
        val page = !tab?.optString("url").isNullOrEmpty()
        val running = downloads.count { it.optString("state") == "progress" }
        action("history", "History", "History") { run("history.show") }
        action("star", "Bookmarks", "Bookmarks") { run("bookmarks.show") }
        action("download", if (running > 0) "Downloads, $running in progress" else "Downloads", if (running > 0) "Downloads · $running" else "Downloads") { run("downloads.show") }
        action("find", "Find in page", "Find", page) { run("find.open") }
        action("print", "Print…", "Print", web || document) { run("page.print") }
        s.content.addView(actions)
        s.content.addView(View(context).apply { setBackgroundColor(palette.line) }, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 1))
        // Desktop site on a web page, as Chrome's (docs/desktop-site.md): a check while the
        // page was loaded as its desktop site; pressing it loads the page again the other way.
        if (web) {
            val on = tab?.optBoolean("desktop") == true
            s.content.addView(sheetRow(context, palette, "desktop", "Desktop site", if (on) "check" else null) {
                open("")
                run("page.desktopSite")
            }.apply {
                accessibilityDelegate = object : View.AccessibilityDelegate() {
                    override fun onInitializeAccessibilityNodeInfo(host: View, info: android.view.accessibility.AccessibilityNodeInfo) {
                        super.onInitializeAccessibilityNodeInfo(host, info)
                        info.className = "android.widget.CheckBox"
                        info.isCheckable = true
                        info.isChecked = on
                    }
                }
            })
        }
        if (document) {
            s.content.addView(sheetRow(context, palette, "download", "Save a copy") { open(""); run("document.save") })
            s.content.addView(sheetRow(context, palette, "external", "Open in another app") { open(""); run("document.openOutside") })
        }
        s.content.addView(sheetRow(context, palette, "qr", "Scan QR code") {
            open("")
            run("scan.code")
        })
        if (workspaces.size > 1) {
            s.content.addView(sheetRow(context, palette, "workspace", "Workspaces", "chevron") { workspaceList(s) })
        }
        if (extensions != null) {
            s.content.addView(sheetRow(context, palette, "extensions", "Extensions", "chevron") { open("extensions") })
        }
        if (update?.optString("phase") == "ready") {
            s.content.addView(sheetRow(context, palette, "update", "Install update to ${update?.optString("version")}") {
                send(JSONObject().put("t", "relaunch")); open("")
            })
        }
        s.content.addView(sheetRow(context, palette, "settings", "Settings") {
            open("")
            send(JSONObject().put("t", "run").put("text", "app.settings"))
        })
        return s
    }

    // The extensions, as the web Mobile shell's sheet (mwshell/Extensions.svelte): a row each,
    // which opens it, its settings at the row's end; then the store and Manage extensions.
    private fun extensionsSheet(): View {
        val s = Sheet(context, "Extensions", palette) { open("") }
        val told = { t: String, id: String, more: JSONObject.() -> Unit -> open(""); send(JSONObject().put("t", t).put("extension", id).apply(more)) }
        val buttons = extensions?.optJSONArray("buttons") ?: JSONArray()
        for (i in 0 until buttons.length()) {
            val b = buttons.getJSONObject(i)
            val id = b.getString("id")
            val name = b.optString("name")
            val row = sheetRow(context, palette, null, name, enabled = b.optBoolean("enabled"), note = b.optString("badge").take(4).ifEmpty { null }) {
                told("extensionClick", id) { put("rect", JSONObject()) }
            } as LinearLayout
            Favicons.of(b.optString("icon"))?.let {
                row.addView(android.widget.ImageView(context).apply { setImageBitmap(it); alpha = if (b.optBoolean("enabled")) 1f else 0.38f }, 0,
                    LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(16) })
            }
            s.content.addView(LinearLayout(context).apply {
                addView(row, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
                addView(IconButton(context, "settings", "Settings for $name").apply {
                    ink = palette.icon; press = palette.press
                    setOnClickListener { told("extensionDetails", id) {} }
                }, LinearLayout.LayoutParams(dp(48), dp(48)))
            })
        }
        if ((extensions?.optInt("installed") ?: 0) > 0) {
            if (buttons.length() == 0) s.content.addView(label(context, 14f, palette.muted).apply { text = "All extensions are off"; setPadding(dp(20), dp(14), dp(20), dp(14)) })
            s.content.addView(hairline(context, palette))
        }
        s.content.addView(sheetRow(context, palette, "plus", "Get extensions") { told("extensionOpenStore", "") {} })
        s.content.addView(sheetRow(context, palette, "extensions", "Manage extensions") { told("extensionsManage", "") {} })
        return s
    }

    // Go's question about adding or removing an extension, or more that one asks for, in the
    // web Mobile shell's words. Go sends the state again with each change, the question with it.
    private var extensionQuestion = 0
    private fun askExtension() {
        val p = extensions?.optJSONObject("prompt")
        val number = p?.optInt("number") ?: 0
        if (number == extensionQuestion) return
        if (extensionQuestion != 0) confirmShown?.end(false)
        extensionQuestion = number
        if (p != null) {
            confirmShown?.end(false)
            val name = "\"${p.optString("name")}\""
            val update = p.optBoolean("update")
            val more = p.optBoolean("more")
            val remove = p.optBoolean("remove")
            val can = p.optJSONArray("can") ?: JSONArray()
            val lines = ArrayList<String>()
            if (!remove) {
                lines.add(if (more) "It also wants to:" else "Version ${p.optString("version")}" + if (update) " also wants:" else "")
                for (i in 0 until can.length()) lines.add("•  " + can.getJSONObject(i).optString("words"))
                if (can.length() == 0) lines.add("No special access")
            }
            val v = Confirm(context, palette,
                if (more) "$name asks for more permissions" else if (update) "$name asks for more" else if (remove) "Remove $name?" else "Add $name?",
                lines.joinToString("\n"), if (update || more) "Allow" else if (remove) "Remove" else "Add extension", danger = false,
                no = if (more) "Don't allow" else if (update) "Keep off" else "Cancel", waits = true) { yes ->
                confirmShown = null
                send(JSONObject().put("t", "extensionAnswerPrompt").put("question", number).put("on", yes))
                backClosesNow()
                report()
            }
            confirmShown = v
            addView(v, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        }
        backClosesNow()
        report()
    }

    // Workspaces, in the menu sheet: where new tabs open, a tick on the one chosen.
    private fun workspaceList(s: Sheet) {
        s.content.removeAllViews()
        s.toTop()
        for (w in workspaces) {
            val id = w.optString("id")
            s.content.addView(sheetRow(context, palette, null, w.optString("name")) {
                workspace = id
                open("")
            }.also { row ->
                val dot = View(context).apply { background = android.graphics.drawable.GradientDrawable().apply { shape = android.graphics.drawable.GradientDrawable.OVAL; setColor(palette.item(w.optString("color", "#9aa0a6"))) } }
                (row as LinearLayout).addView(dot, 0, LinearLayout.LayoutParams(dp(10), dp(10)).apply { marginEnd = dp(16) })
                if (id == workspace) row.addView(label(context, 14f, palette.accent).apply { text = "✓" })
                row.isSelected = id == workspace
            })
        }
    }

    private inner class NewTabActions : NewTab.Actions {
        override fun send(m: JSONObject) = this@MobileNativeShell.send(m)
        override fun reopen(row: JSONObject) {
            leaving = active
            send(JSONObject().put("t", "chooseSuggestion").put("row", row).put("newTab", false))
        }
        override fun holdLink(url: String, title: String, extra: List<HeldRow>) = this@MobileNativeShell.holdLink(url, title, extra)
        override fun holdFolder(folder: JSONObject) = this@MobileNativeShell.holdFolder(folder)
        override fun background() = chooseBackground()
        override fun sized() = scenery.draw()
        override fun seen(now: Boolean) = scenery.visible(now)
        // The density, from a section's ⋯: the one choice Settings, Appearance has too.
        override fun density() = hold("Density") { s ->
            rowsSheet(s, palette, "Density", listOf("compact" to "Compact", "tiles" to "Tiles", "list" to "List").map { (value, name) ->
                HeldRow(null, name, current = value == fit) {
                    open("")
                    send(JSONObject().put("t", "setPref").put("name", "density").put("value", value))
                }
            })
        }
    }

    private inner class SwitcherActions : Switcher.Actions {
        override fun pick(id: Long) = this@MobileNativeShell.pick(id)
        override fun closeTab(id: Long) = closeTabs(listOf(id))
        override fun mute(tab: JSONObject) = this@MobileNativeShell.mute(tab)
        override fun view(v: String) = send(JSONObject().put("t", "setPref").put("name", "switcherView").put("value", v))
        override fun card(id: Long) {
            cardTab = id
            cardFrom = "switcher"
            open("card")
        }
        override fun group(id: String) = openGroup(id)
        override fun closeGroup(id: String) {
            val g = groups.firstOrNull { it.getString("id") == id } ?: return
            if (Switcher.memberTabs(g, tabs).size > 1) openGroup(id)
            this@MobileNativeShell.closeGroup(g)
        }
        override fun workspace(id: String) {
            workspace = id
            draw()
        }
        override fun holdGroup(id: String) = this@MobileNativeShell.holdGroup(id)
        override fun holdWorkspace(id: String) = this@MobileNativeShell.holdWorkspace(id)
        override fun dropTab(id: Long, onto: Long, group: String?) {
            val into = group ?: groups.firstOrNull { Switcher.inGroup(it, onto) }?.getString("id")
            send(if (into != null) JSONObject().put("t", "addToGroup").put("id", id).put("group", into)
                 else JSONObject().put("t", "createGroup").put("ids", JSONArray().put(onto).put(id)))
        }
        override fun moveGroup(group: String, before: Long) {
            send(JSONObject().put("t", "moveGroup").put("group", group).put("id", before))
        }
    }

    private inner class StripActions : Strip.Actions {
        override fun groupSheet() = openGroup(activeGroup()?.getString("id") ?: "")
        override fun pick(id: Long) = this@MobileNativeShell.pick(id)
        override fun closeTab(id: Long) = closeTabs(listOf(id))
        override fun newTabInGroup() = newTab(active)
        override fun card(id: Long) {
            cardTab = id
            cardFrom = ""
            open("card")
        }
    }

    private fun openGroup(id: String) {
        sheetGroup = id
        open("group")
    }

    // A group's sheet: its name, colour, tabs, New tab in it, Ungroup, and Close group.
    private fun groupSheetView(): View? {
        val g = groups.firstOrNull { it.getString("id") == sheetGroup } ?: return null
        val members = Switcher.memberTabs(g, tabs)
        val s = Sheet(context, "Group", palette) { open("") }
        groupSheet(s, palette, g, members, switcherView == "grid",
            change = { fields -> fields.put("t", "editGroup").put("group", sheetGroup); send(fields) },
            pick = { pick(it) },
            closeTab = { closeTabs(listOf(it)) },
            newTab = { newTab(members.lastOrNull()?.getLong("id") ?: active) },
            ungroup = { send(JSONObject().put("t", "ungroup").put("group", sheetGroup)); open("") },
            closeGroup = { closeGroup(g) })
        return s
    }

    // Closes a group's tabs, Go asking first over whatever shows (askLeaving), but for a group
    // of one with nothing to lose: that is closing its tab. With the last tabs Go opens a new
    // one first, as closing the last tab does. The sheet goes with the group.
    private fun closeGroup(g: JSONObject) =
        send(JSONObject().put("t", "closeGroup").put("group", g.getString("id"))
            .put("ask", Switcher.memberTabs(g, tabs).size > 1).put("spare", workspace))

    private fun mute(tab: JSONObject) =
        send(JSONObject().put("t", "muteTab").put("id", tab.getLong("id")).put("on", !tab.optBoolean("muted")))

    // A card's menu: Mute Tab while it plays, Add to group, Remove from group while it is in one, and Close.
    private fun cardSheet(): View? {
        val tab = tabs.firstOrNull { it.getLong("id") == cardTab } ?: return null
        val own = groups.firstOrNull { Switcher.inGroup(it, cardTab) }
        val same = groups.filter { it !== own && (Switcher.memberTabs(it, tabs).firstOrNull()?.optString("workspace") ?: "") == tab.optString("workspace") }
        val s = Sheet(context, "Tab", palette) { open("") }
        cardMenu(s, palette, tab, own != null, same,
            rename = { name ->
                if (name != tabLabel(tab)) send(JSONObject().put("t", "renameTab").put("id", cardTab).put("text", if (name == tab.optString("title")) "" else name))
                back(cardFrom)
            },
            mute = { mute(tab); open("") },
            add = { send(JSONObject().put("t", "addToGroup").put("id", cardTab).put("group", it)); back(cardFrom) },
            // A group is what was asked for, not a page to go to: no keyboard.
            newGroup = { newTab(cardTab, false) },
            remove = { send(JSONObject().put("t", "removeFromGroup").put("id", cardTab)); back(cardFrom) },
            close = { closeTabs(listOf(cardTab)); if (sheet == "card") back(cardFrom) })
        return s
    }

    // What a long press on a link or an image offers.
    private fun linkSheetView(): View? {
        val m = pressed ?: return null
        // Go keeps the menu until it hears how it went.
        val closed = { send(JSONObject().put("t", "contextMenuClose").put("id", m.optInt("id"))) }
        val s = Sheet(context, "Link", palette) { closed(); open("") }
        linkSheet(s, palette, m, workspaces, open = { fields ->
            closed()
            open("")
            fields.put("t", "newTab")
            send(fields)
        }, choose = { item ->
            send(JSONObject().put("t", "contextMenuChoose").put("id", m.optInt("id")).put("item", item))
            if (item == "link.copy") copied()
            open("")
        }, copy = { address ->
            closed()
            open("")
            copyLink(address)
        })
        return s
    }

    // MARK: What a hold gives

    // Opens a held thing's sheet: name for a screen reader, back the sheet it goes back to.
    private fun hold(name: String, back: String = "", fill: (Sheet) -> Unit) {
        heldName = name
        heldBack = back
        heldFill = fill
        open("held")
    }

    private fun chooseBackground() = hold("Background") { s ->
        // The bars show what Blur and Tint do.
        s.over(if (addressBarPosition == "top" && activeGroup() == null) 0 else bottomStack.height)
        BackgroundPanel(s, palette, scenery) { open("") }
    }

    // Back to where a held sheet came from: the switcher keeps the workspace it showed.
    private fun back(to: String) {
        val shown = workspace
        open(to)
        if (to == "switcher") {
            workspace = shown
            draw()
        }
    }

    // The sheet a link in the page gives, for anything else that is a page: New tab, In group,
    // Copy link and Share, the shell's own, then the thing's own rows.
    private fun holdLink(url: String, title: String, extra: List<HeldRow> = emptyList()) {
        val ids = JSONArray()
        for (id in listOf("link.newTab", "link.copy", "link.share")) ids.put(JSONObject().put("id", id))
        val menu = JSONObject().put("link", url).put("linkText", title).put("tab", active).put("actions", ids)
        hold("Link") { s ->
            linkSheet(s, palette, menu, workspaces, open = { fields ->
                open("")
                fields.put("t", "newTab")
                send(fields)
            }, choose = { item ->
                open("")
                if (item == "link.copy") copyLink(url) else send(JSONObject().put("t", "shareText").put("text", url))
            }, copy = { open(""); copyLink(it) }, extra = extra)
        }
    }

    private fun copyLink(url: String) {
        send(JSONObject().put("t", "copyText").put("text", url))
        copied()
    }

    // Link copied, said as Chrome says it; from Android 13 the system says it itself.
    private fun copied() {
        if (android.os.Build.VERSION.SDK_INT < 33) android.widget.Toast.makeText(context, "Link copied", android.widget.Toast.LENGTH_SHORT).show()
    }

    // The tab count's: New tab, New tab in group while in one, and Close this tab.
    private fun holdCount() = hold("Tab actions") { s ->
        rowsSheet(s, palette, "", listOfNotNull(
            HeldRow("plus", "New tab") { newTab(0) },
            if (activeGroup() != null) HeldRow("group", "New tab in group") { newTab(active) } else null,
            HeldRow("close", "Close this tab") { open(""); closeTabs(listOf(active)) },
        ))
    }

    // A hold on Back or Forward in the menu: Go lists the tab's history (receive's
    // "history"), and the pages that way show nearest first, each going there in one step,
    // then the whole of History.
    private var historySide = ""
    private fun holdHistory(side: String) {
        historySide = side
        send(JSONObject().put("t", "listHistory"))
    }

    private fun showHistory(m: JSONObject) {
        val side = historySide
        val id = m.optLong("tab")
        if (side.isEmpty() || id != active) return
        historySide = ""
        val entries = m.optJSONArray("entries") ?: JSONArray()
        val current = m.optInt("current")
        // At most 12, as the web shell's (HISTORY_ROWS): Show full history has the rest.
        val indexes = (if (side == "back") (current - 1 downTo 0) else (current + 1 until entries.length())).take(12)
        val host = { u: String -> SiteNames.shown(u).replace(Regex("^https?://(www\\.)?"), "").trimEnd('/') }
        val rows = indexes.map { i ->
            val e = entries.getJSONObject(i)
            val url = e.optString("url")
            val title = e.optString("title")
            HeldRow(null, title.ifEmpty { host(url) }, note = if (title.isNotEmpty()) host(url).substringBefore('/') else null) {
                open(""); send(JSONObject().put("t", "goToHistory").put("id", id).put("index", i))
            }
        } + HeldRow("history", "Show full history") { open(""); send(JSONObject().put("t", "run").put("text", "history.show")) }
        val name = if (side == "back") "Back history" else "Forward history"
        hold(name) { s -> rowsSheet(s, palette, name, rows) }
    }

    // The bar's, at rest: Go says what is copied would open (pasteTarget), and the sheet opens
    // with the answer: Paste and go first, saying where, unless nothing is copied. On a page it
    // goes there in this tab, with the page's Copy link and Share after it; on Tabs or one of our
    // pages, in a new tab, with New tab after it. An empty tab with nothing copied gives no sheet.
    // What another app copied Go leaves unread, as Android tells the person when it is read: the
    // row then says no more than Paste and go, and choosing it asks again, to read it.
    private fun holdBar() {
        pasted = ::openHold
        send(JSONObject().put("t", "pasteTarget"))
    }

    private fun openHold(row: JSONObject?, unread: Boolean) {
        val onTabs = sheet == "switcher"
        val tab = activeTab()
        val inNew = onTabs || !tab?.optString("page").isNullOrEmpty()
        val url = linkOf(tab)
        val title = tab?.optString("title") ?: ""
        val opens = row?.let { if (it.optString("kind") == "search") "${it.optString("detail")}: ${it.optString("title")}" else bare(it.optString("url")) }
        fun go(row: JSONObject?) {
            if (row != null && inNew) return openRow(row)
            open("")
            if (row == null) return android.widget.Toast.makeText(context, "Nothing to paste", android.widget.Toast.LENGTH_SHORT).show()
            send(JSONObject().put("t", "chooseSuggestion").put("row", row).put("newTab", false))
            focusPage()
        }
        val paste = if (row == null && !unread) null
        else HeldRow("paste", "Paste and go", under = if (opens != null && inNew) "$opens · in a new tab" else opens) { _ ->
            if (row != null) return@HeldRow go(row)
            pasted = { read, _ -> go(read) }
            send(JSONObject().put("t", "pasteTarget").put("read", true))
        }
        val rows = if (inNew) listOfNotNull(paste, HeldRow("plus", "New tab") { newTab(0) })
        else listOfNotNull(
            paste,
            if (url.isNotEmpty()) HeldRow("copy", "Copy link") { open(""); copyLink(url) } else null,
            if (url.isNotEmpty()) HeldRow("share", "Share") { open(""); send(JSONObject().put("t", "shareText").put("text", url)) } else null,
        )
        if (rows.isEmpty()) return
        // The workspace the Tabs page showed, which opening a sheet over it keeps.
        hold(if (inNew) "Bar actions" else "Address actions", if (onTabs) "switcher" else "") { s ->
            if (inNew) rowsSheet(s, palette, "", rows)
            else rowsSheet(s, palette, title.ifEmpty { url }, sub = if (title.isNotEmpty() && url.isNotEmpty()) bare(url) else null, rows = rows)
        }
    }

    // The colours a group or a workspace can take, the one it has marked.
    private fun colourRows(current: String, pick: (String) -> Unit) =
        palette.hues.map { h -> HeldRow(null, h.name, dot = h.color, current = h.color == current) { back("switcher"); pick(h.color) } }

    // A group card's, in the switcher: Rename, Colour, Ungroup and Close group.
    private fun holdGroup(id: String) {
        val g = groups.firstOrNull { it.getString("id") == id } ?: return
        val name = Switcher.groupLabel(g)
        hold("Group actions", "switcher") { s ->
            rowsSheet(s, palette, name, listOf(
                HeldRow("edit", "Rename", name = g.optString("name")) { v ->
                    back("switcher")
                    if (v.isNotEmpty()) send(JSONObject().put("t", "editGroup").put("group", id).put("name", v))
                },
                HeldRow(null, "Colour", dot = g.optString("color")) {
                    hold("Colour", "switcher") { c -> rowsSheet(c, palette, name, colourRows(g.optString("color")) { color ->
                        send(JSONObject().put("t", "editGroup").put("group", id).put("color", color))
                    }) }
                },
                HeldRow("tab", "Ungroup") { back("switcher"); send(JSONObject().put("t", "ungroup").put("group", id)) },
                HeldRow("close", "Close group", danger = true) { openGroup(id); closeGroup(g) },
            ))
        }
    }

    // A bookmark folder's, on the new tab page: Open all, its own bookmarks in this tab and
    // new ones behind it, and Open all in a group, while it has any of its own; Rename; Move
    // to…, a sheet of the folders it can go into, while there is another to go into; and
    // Delete, which asks first while it holds anything.
    private fun holdFolder(f: JSONObject) {
        val id = f.getString("id")
        val title = f.optString("title")
        val own = bookmarks.any { it.optString("parent") == id && it.optString("kind") == "bookmark" }
        val holds = bookmarks.any { it.optString("parent") == id }
        val elsewhere = foldersFor(bookmarks, id).any { it.id != f.optString("parent") }
        hold("Folder actions") { s ->
            rowsSheet(s, palette, title, listOfNotNull(
                if (own) HeldRow("tab", "Open all") { open(""); openFolder(id, false) } else null,
                if (own) HeldRow("group", "Open all in a group") { open(""); openFolder(id, true) } else null,
                HeldRow("edit", "Rename", name = title) { v ->
                    open("")
                    if (v.isNotEmpty()) send(JSONObject().put("t", "renameBookmark").put("bookmark", id).put("title", v))
                },
                if (elsewhere) HeldRow("folder", "Move to…") {
                    hold("Move “$title” to") { m ->
                        moveSheet(m, palette, f, bookmarks, move = { parent ->
                            open("")
                            send(JSONObject().put("t", "moveBookmark").put("bookmark", id).put("parent", parent))
                        }, cancel = { open("") })
                    }
                } else null,
                HeldRow("close", "Delete", danger = true, ask = if (holds) "Delete $title and all it holds?" else null) {
                    open("")
                    send(JSONObject().put("t", "removeBookmark").put("bookmark", id))
                },
            ))
        }
    }

    // A folder's Open all, as the web Mobile shell's: Go opens its own bookmarks (openFolder),
    // the first in this tab and the rest behind it, in a group named after the folder when
    // asked so. Of a big folder Go asks first (openFolderAsk, docs/bookmark-folders.md): its
    // question shows as the shell's own (Confirm), as a folder's Delete asks, in Go's words, and
    // only its Open all opens them; Cancel, the back key or a tap outside answers no.
    private fun openFolder(id: String, asGroup: Boolean) {
        send(JSONObject().put("t", "openFolder").put("bookmark", id).put("asGroup", asGroup).put("here", true))
    }
    private var confirmShown: Confirm? = null
    private fun askOpenFolder(ask: JSONObject) {
        confirmShown?.end(false)
        val v = Confirm(context, palette, ask.optString("title"), ask.optString("line"), ask.optString("yes"), danger = false) { open ->
            confirmShown = null
            send(JSONObject().put("t", "openFolderAnswer").put("id", ask.optInt("id")).put("open", open))
            backClosesNow()
            report()
        }
        confirmShown = v
        // Over everything, a page's dialog too, which is drawn anew as dialogs come and go.
        addView(v, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        backClosesNow()
        report()
    }

    // Go's one question before pages close together (docs/leave-site.md), as closing a group,
    // or null once it is answered or gone. The back key and a tap outside change nothing.
    private var leavingShown: Confirm? = null
    private fun askLeaving(ask: JSONObject?) {
        leavingShown?.let { leavingShown = null; it.end(false) }
        if (ask != null) {
            val lists = ask.optJSONArray("lists") ?: JSONArray()
            val v = Confirm(context, palette, ask.optString("title"), "", ask.optString("leave"), danger = false,
                no = ask.optString("stay"), body = if (lists.length() > 0) leavingLists(context, palette, lists) else null,
                said = lists.optJSONObject(0)?.optString("line") ?: "") { leave ->
                if (leavingShown != null) {
                    leavingShown = null
                    send(JSONObject().put("t", "answerLeaving").put("id", ask.optInt("id")).put("leave", leave))
                    backClosesNow()
                    report()
                }
            }
            leavingShown = v
            addView(v, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        }
        backClosesNow()
        report()
    }

    // A workspace chip's: Rename, Colour and Workspace settings.
    private fun holdWorkspace(id: String) {
        val w = workspaces.firstOrNull { it.optString("id") == id } ?: return
        val name = w.optString("name")
        hold("Workspace actions", "switcher") { s ->
            rowsSheet(s, palette, name, listOf(
                HeldRow("edit", "Rename", name = name) { v ->
                    back("switcher")
                    if (v.isNotEmpty()) send(JSONObject().put("t", "renameWorkspace").put("workspace", id).put("text", v))
                },
                HeldRow(null, "Colour", dot = w.optString("color", "#9aa0a6")) {
                    hold("Colour", "switcher") { c -> rowsSheet(c, palette, name, colourRows(w.optString("color")) { color ->
                        send(JSONObject().put("t", "editWorkspace").put("workspace", id).put("text", name).put("color", color))
                    }) }
                },
                HeldRow("settings", "Workspace settings") { open(""); send(JSONObject().put("t", "openWorkspaceSettings")) },
            ))
        }
    }

    // The star's panel for the bookmark Go named, while it is still one.
    private fun bookmarkSheetView(): View? {
        val p = marked ?: return null
        val b = bookmarks.firstOrNull { it.optString("id") == p.optString("id") } ?: return null
        val added = p.optBoolean("new")
        val s = Sheet(context, if (added) "Bookmarked" else "Edit bookmark", palette) { open("") }
        bookmarkSheet(s, palette, b, added, bookmarks, save = { title, parent ->
            send(JSONObject().put("t", "saveBookmark").put("bookmark", b.getString("id")).put("title", title).put("parent", parent))
            open("")
        }, remove = {
            send(JSONObject().put("t", "removeBookmark").put("bookmark", b.getString("id")))
            open("")
        })
        return s
    }

    // MARK: Tabs

    // A new tab, or with a tab's id, one in that tab's group, starting one with it when it has none.
    // What the new tab's Downloads row says after its name: a running download's name with how
    // far it has got, or Waiting while its network is gone, else the latest's name; empty while
    // the list is empty, for no row.
    private fun downloadNote(): String {
        val d = downloads.firstOrNull { it.optString("state") == "progress" } ?: downloads.firstOrNull() ?: return ""
        val total = d.optLong("total", -1)
        val name = d.optString("name")
        if (d.optString("waitsFor").isNotEmpty()) return "$name · Waiting"
        return if (d.optString("state") == "progress" && total > 0) "$name · ${d.optLong("received") * 100 / total}%" else name
    }

    // The new tab's Downloads row follows the list at most once a second, its label alone.
    private var notePending = false
    private fun noteDownloads() {
        if (notePending) return
        notePending = true
        postDelayed({
            notePending = false
            if (newTabPage.isShown) newTabPage.download(downloadNote())
        }, 1000)
    }

    // A new tab, in groupWith's group when given, whose address takes the keyboard.
    private fun newTab(groupWith: Long, keyboard: Boolean = true) {
        open("")
        wanted = keyboard
        send(if (groupWith != 0L) JSONObject().put("t", "newTab").put("groupWith", groupWith)
             else JSONObject().put("t", "newTab").put("workspace", workspace))
    }

    private fun pick(id: Long) {
        open("")
        if (id != active) send(JSONObject().put("t", "activateTab").put("id", id)) else focusPage()
    }

    // No tabs is a new tab: closing the last ones leaves one, in the workspace new tabs open
    // in, opened first so the window is never without a tab; Back on it closes it, and with
    // it the app (docs/daily-driver.md, A new tab). Closing the active tab of a group goes
    // to its neighbour in the group.
    private fun closeTabs(ids: List<Long>) {
        val group = groups.firstOrNull { Switcher.inGroup(it, active) }
        if (ids.size >= tabs.size) {
            open("")
            send(JSONObject().put("t", "newTab").put("workspace", workspace))
        } else if (active in ids && group != null) {
            val members = Switcher.memberTabs(group, tabs).map { it.getLong("id") }
            val left = members.filter { it !in ids }
            val at = members.indexOf(active)
            left.getOrNull(minOf(at, left.size - 1))?.let { send(JSONObject().put("t", "activateTab").put("id", it)) }
        }
        for (id in ids) send(JSONObject().put("t", "closeTab").put("id", id))
    }

    // The tab before or after the active one: in its group while it is in one.
    private fun swipe(by: Int) {
        beside(by)?.let { send(JSONObject().put("t", "activateTab").put("id", it.getLong("id"))) }
    }

    // The tab a swipe that way goes to, or null at the end.
    private fun beside(by: Int): JSONObject? {
        val group = groups.firstOrNull { Switcher.inGroup(it, active) }
        val list = if (group != null) Switcher.memberTabs(group, tabs) else tabs
        val at = list.indexOfFirst { it.getLong("id") == active }
        return if (at < 0) null else list.getOrNull(at + by)
    }

    // MARK: Editing the address

    // A tap turns the pill into the field, with the whole address selected.
    private fun begin() {
        if (editing) return
        editing = true
        if (sheet.isNotEmpty()) open("")
        send(JSONObject().put("t", "focusShell"))
        backClosesNow()
        forget()
        address.setText(SiteNames.shown(linkOf(activeTab())))
        // After the tap that focused it has placed the cursor: the whole address, as on the web.
        address.post { if (editing) address.selectAll() }
        draw()
        imm().showSoftInput(address, InputMethodManager.SHOW_IMPLICIT)
    }

    private fun end() {
        if (!editing) return
        editing = false
        asked++
        forget()
        suggest(JSONArray())
        backClosesNow()
        imm().hideSoftInputFromWindow(windowToken, 0)
        draw()
    }

    private fun forget() {
        address.completion = ""
        completing = null
        typedBefore = ""
        deleted = false
        declined.clear()
    }

    // Typing asks Go for suggestions. A letter that is the completion's next one keeps the rest
    // of it until Go answers; a Backspace declines it, so what is typed can be searched for.
    private fun typed() {
        clear.visibility = if (address.text.isNotEmpty()) VISIBLE else GONE
        val text = address.text.toString()
        val was = typedBefore
        // A keyboard ending a word can put the same letters in again.
        if (text == was && text.isNotEmpty()) return
        val whole = was + address.completion
        typedBefore = text
        deleted = text.length < was.length
        if (address.completion.isNotEmpty()) {
            if (deleted && address.drawn.isNotEmpty()) declined.add(whole.lowercase())
            val goesOn = text.length > was.length && text.startsWith(was) && whole.startsWith(text, ignoreCase = true)
            address.completion = if (goesOn) whole.substring(text.length) else ""
            if (address.completion.isEmpty()) completing = null
        }
        if (text.isEmpty()) declined.clear()
        if (text.isBlank()) {
            asked++
            suggest(JSONArray())
        } else {
            send(JSONObject().put("t", "suggest").put("id", ++asked).put("text", text).put("rows", 6)
                .put("kinds", JSONArray(listOf("address", "search", "history", "action"))))
        }
    }

    // Go's list for what is typed now, and the address it completes to, drawn after the caret.
    private fun answer(items: JSONArray) {
        answeredAsk = asked
        items.optJSONObject(0)?.takeIf { it.optString("kind") == "action" }?.let { address.announceForAccessibility("Enter: ${it.optString("title")}") }
        val first = items.optJSONObject(0)
        val rest = first?.optString("inline") ?: ""
        val text = address.text.toString()
        val completes = rest.isNotEmpty() && !deleted && (text + rest).lowercase() !in declined
        completing = if (completes) first else null
        address.completion = if (completes) rest else ""
        suggest(items)
    }

    // Enter goes where the field shows: the address it completes to, else what is typed, which
    // may name an action, first in the list for it.
    private fun enter() {
        val row = completing
        val action = answered.optJSONObject(0)?.takeIf { it.optString("kind") == "action" && answeredAsk == asked }
        if (row != null && address.drawn.isNotEmpty()) choose(row) else if (action != null) choose(action) else go(address.text.toString())
    }

    private fun choose(row: JSONObject) {
        send(JSONObject().put("t", "chooseSuggestion").put("row", row).put("newTab", false))
        leave()
    }

    // The suggestions, from the field outwards: over a field at the foot with the first
    // nearest it, or, as suggestionsFromTop has it, from the screen's top down, covering the
    // page to the field; under one on top. Each 48dp: an icon for its kind, the title, under it the
    // address or what a tap does, and ↖, which puts it in the field to keep editing.
    private fun suggest(items: JSONArray) {
        suggestions.removeAllViews()
        // First what Enter does: the page the field completes to, then the search, a tap away;
        // with nothing completed, the address typed when it is one, else its search.
        answered = items
        val listed = (0 until items.length()).map { items.getJSONObject(it) }
        val search = listed.firstOrNull { it.optString("kind") == "search" }
        val page = listed.firstOrNull()?.takeIf { completing != null && address.drawn.isNotEmpty() && it.optString("inline").isNotEmpty() }
        val typedWhole = listed.firstOrNull { it.optString("kind") == "address" && it.optString("inline").isEmpty() }
        val action = listed.firstOrNull()?.takeIf { it.optString("kind") == "action" }
        val first = if (page != null) listOfNotNull(page, search) else if (action != null) listOfNotNull(action, search) else listOfNotNull(typedWhole ?: search)
        val rows = first + listed.filter { row -> first.none { it === row } }
        val fromTop = addressBarPosition != "top" && suggestionsFromTop
        val ordered = if (addressBarPosition == "top" || fromTop) rows else rows.reversed()
        suggestions.layoutParams.height = if (fromTop) LayoutParams.MATCH_PARENT else LayoutParams.WRAP_CONTENT
        for (item in ordered) {
            val url = item.optString("url")
            val kind = item.optString("kind")
            val title = item.optString("title").ifEmpty { url }
            val under = if (kind == "history") bare(url) else if (kind == "action") item.optString("note") else item.optString("detail")
            val row = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(dp(16), 0, 0, 0)
                isClickable = true
                setOnClickListener { choose(item) }
                background = android.graphics.drawable.StateListDrawable().apply {
                    addState(intArrayOf(android.R.attr.state_pressed), android.graphics.drawable.ColorDrawable(palette.press))
                    // Enter runs this one, rather than searching.
                    if (item === action) addState(intArrayOf(), android.graphics.drawable.ColorDrawable(palette.accentTint))
                }
            }
            asButton(row, if (kind == "history") "Go to $title" else if (kind == "action") listOf(title, under, "Action").filter { it.isNotEmpty() }.joinToString(", ") else "$title, $under")
            // Held, the link sheet, with Remove from history for a page from history.
            if (url.isNotEmpty() && kind != "search") row.setOnLongClickListener {
                holdLink(url, title, if (kind == "history") listOf(
                    HeldRow("close", "Remove from history", danger = true) { open(""); send(JSONObject().put("t", "forgetPage").put("url", url)) },
                ) else emptyList())
                true
            }
            row.addView(IconView(context, if (kind == "address") "globe" else kind, palette.icon), LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(16) })
            val lines = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
            // A workspace a tab is moved to has its dot before its name.
            val place = item.optString("place")
            if (place.isEmpty()) lines.addView(label(context, 14f, palette.text).apply { text = title })
            else lines.addView(LinearLayout(context).apply {
                gravity = Gravity.CENTER_VERTICAL
                addView(label(context, 14f, palette.text).apply { text = title.removeSuffix(place) })
                addView(dot(context, palette, item.optString("color"), dp(8)), LinearLayout.LayoutParams(dp(8), dp(8)).apply { marginEnd = dp(5) })
                addView(label(context, 14f, palette.text).apply { text = place })
            })
            if (under.isNotEmpty()) lines.addView(label(context, 12f, palette.muted).apply { text = under })
            row.addView(lines, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            suggestions.addView(row, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48)))
            // Nothing of an action to edit.
            if (kind == "action") {
                row.addView(label(context, 11f, palette.muted).apply {
                    text = "Action"
                    setPadding(dp(6), dp(1), dp(6), dp(1))
                    background = rounded(android.graphics.Color.TRANSPARENT, dpf(4), palette.line, dp(1))
                }, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply { marginStart = dp(12); marginEnd = dp(16) })
                continue
            }
            val fill = IconButton(context, if (addressBarPosition == "top") "fill" else "fillDown", "Edit $title").apply {
                ink = palette.icon; press = palette.press
                val puts = if (kind == "search") title else url
                setOnClickListener { address.setText(puts); address.setSelection(puts.length) }
            }
            row.addView(fill, LinearLayout.LayoutParams(dp(48), dp(48)))
        }
        suggestions.visibility = if (rows.isEmpty()) GONE else VISIBLE
        report()
    }

    private fun go(text: String) {
        if (text.isBlank()) return
        send(JSONObject().put("t", "navigate").put("text", SiteNames.addressOf(text.trim(), activeTab()?.optString("url") ?: "")))
        leave()
    }

    // Editing ends and the page has the keyboard.
    private fun leave() {
        address.clearFocus()
        end()
        focusPage()
    }

    // MARK: The Tabs page's field

    private fun makeTabsRow() {
        tabsRow.orientation = LinearLayout.HORIZONTAL
        tabsRow.gravity = Gravity.CENTER_VERTICAL
        tabsRow.visibility = GONE
        tabsField.apply {
            background = null
            setSingleLine(true)
            setTextSize(TypedValue.COMPLEX_UNIT_SP, 14f)
            setPadding(dp(8), 0, dp(8), 0)
            gravity = Gravity.CENTER_VERTICAL
            hint = "Search tabs or visit a site"
            contentDescription = "Search tabs or visit a site"
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_URI or InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS
            imeOptions = EditorInfo.IME_ACTION_GO or EditorInfo.IME_FLAG_NO_EXTRACT_UI
            setOnFocusChangeListener { _, has ->
                if (has && tabsHeld) {
                    post { clearFocus() }
                    return@setOnFocusChangeListener
                }
                if (has == tabsTyping) return@setOnFocusChangeListener
                tabsTyping = has
                if (has) {
                    send(JSONObject().put("t", "focusShell"))
                    imm().showSoftInput(this, InputMethodManager.SHOW_IMPLICIT)
                } else imm().hideSoftInputFromWindow(windowToken, 0)
                draw()
            }
            addTextChangedListener(object : TextWatcher {
                override fun beforeTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) {}
                override fun onTextChanged(s: CharSequence?, a: Int, b: Int, c: Int) {}
                override fun afterTextChanged(s: Editable?) { if (sheet == "switcher") tabsTyped() }
            })
            // Held at rest, it gives the bar's sheet, as the address does.
            setOnTouchListener { _, e ->
                if (e.actionMasked == MotionEvent.ACTION_DOWN) tabsHeld = false
                false
            }
            setOnLongClickListener {
                if (tabsTyping) return@setOnLongClickListener false
                tabsHeld = true
                holdBar()
                true
            }
        }
        onEnter(tabsField) { tabsEnter() }
        tabsClear.iconSize = 18f
        tabsClear.visibility = GONE
        tabsClear.setOnClickListener { tabsField.setText(""); tabsField.requestFocus() }
        tabsRow.addView(tabsGlass, LinearLayout.LayoutParams(dp(18), dp(18)).apply { marginStart = dp(14) })
        tabsRow.addView(tabsField, LinearLayout.LayoutParams(0, LayoutParams.MATCH_PARENT, 1f))
        tabsRow.addView(tabsClear, LinearLayout.LayoutParams(dp(48), dp(48)))
    }

    // What is typed filters the cards at once, and asks Go for the two rows.
    private fun tabsTyped() {
        val text = tabsField.text.toString()
        tabsClear.visibility = if (text.isNotEmpty()) VISIBLE else GONE
        if (text.isBlank()) {
            tabsAsked = 0
            tabsRows = emptyList()
            showTabsRows()
        } else {
            tabsAsked = ++asked
            tabsAnswers = text
            send(JSONObject().put("t", "suggest").put("id", tabsAsked).put("text", text).put("rows", 5)
                .put("kinds", JSONArray(listOf("address", "search", "history"))))
        }
        draw()
    }

    // The first row is the address the text makes or completes, when it does, then its search.
    private fun tabsAnswer(items: JSONArray) {
        val rows = (0 until items.length()).map { items.getJSONObject(it) }
        val visit = rows.firstOrNull()?.takeIf { it.optString("kind") == "address" || it.optString("inline").isNotEmpty() }
        tabsRows = listOfNotNull(visit, rows.firstOrNull { it.optString("kind") == "search" })
        showTabsRows()
    }

    // The rows on the cards beside the bar, in the place of the address's suggestions, the
    // cards keeping clear of them.
    private fun showTabsRows() {
        suggestions.removeAllViews()
        suggestions.layoutParams.height = LayoutParams.WRAP_CONTENT
        for (row in tabsRows) {
            val search = row.optString("kind") == "search"
            val title = if (search) row.optString("title") else bare(row.optString("url"))
            val does = if (search) row.optString("detail") + " in a new tab" else "Visit in a new tab"
            val v = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                setPadding(dp(16), 0, dp(16), 0)
                isClickable = true
                setOnClickListener { openRow(row) }
                background = android.graphics.drawable.StateListDrawable().apply {
                    addState(intArrayOf(android.R.attr.state_pressed), android.graphics.drawable.ColorDrawable(palette.press))
                }
            }
            asButton(v, "$title, $does")
            v.addView(IconView(context, if (search) "search" else "globe", palette.icon), LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(16) })
            val lines = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
            lines.addView(label(context, 14f, palette.text).apply { text = title })
            lines.addView(label(context, 12f, palette.muted).apply { text = does })
            v.addView(lines, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            suggestions.addView(View(context).apply { setBackgroundColor(palette.line) }, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 1))
            suggestions.addView(v, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48)))
        }
        suggestions.visibility = if (tabsRows.isEmpty()) GONE else VISIBLE
        val covered = tabsRows.size * (dp(48) + 1)
        val top = addressBarPosition == "top"
        switcher.setPadding(0, if (top) covered else 0, 0, if (top) 0 else covered)
    }

    // Enter shows the first tab found, or else takes the first row; before Go has answered for
    // what is typed now, what is typed goes as it is.
    private fun tabsEnter() {
        val text = tabsField.text.toString()
        if (text.isBlank()) return
        if (switcher.first != 0L) return pick(switcher.first)
        val row = if (tabsAnswers == text) tabsRows.firstOrNull() else null
        if (row != null) return openRow(row)
        val to = workspace
        open("")
        send(JSONObject().put("t", "newTab").put("workspace", to).put("text", text.trim()).put("typed", true))
    }

    // A row in a new tab, in the workspace new tabs open in.
    private fun openRow(row: JSONObject) {
        val to = workspace
        open("")
        send(JSONObject().put("t", "chooseSuggestion").put("row", row).put("newTab", true).put("workspace", to))
    }

    // The Tabs page closed: its field forgets what it held.
    private fun endTabs() {
        if (tabsField.text.isEmpty() && !tabsTyping && tabsRows.isEmpty()) return
        tabsField.setText("")
        tabsClear.visibility = GONE
        tabsField.clearFocus()
        tabsAsked = 0
        tabsRows = emptyList()
        showTabsRows()
    }

    // An address as a row shows it: without its scheme and www., nor a bare site's slash.
    private fun bare(url: String): String =
        SiteNames.shown(url).replace(Regex("^https?://(www\\.)?"), "").replace(Regex("^([^/]*)/$"), "$1")

    private fun focusPage() {
        if (active != 0L && layoutShows == active) send(JSONObject().put("t", "focusTab").put("id", active))
    }

    private fun imm() = context.getSystemService(Context.INPUT_METHOD_SERVICE) as InputMethodManager

    // MARK: The layout, as the SDK sends it

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        super.onLayout(changed, l, t, r, b)
        report()
    }

    // The toolbar is right over Android's navigation bar, with nothing over either; the Background
    // panel leaves both in view.
    private fun toolbarAtFoot() = addressBarPosition != "top" && !gone && !full() && webApp == null && !keyboardUp &&
        (sheet.isEmpty() || sheet == "held" && heldName == "Background") &&
        dialogShown == null && confirmShown == null && leavingShown == null

    private fun report() {
        if (!snapshotted || width == 0) return
        val w = (width / density).toDouble()
        val h = (height / density).toDouble()
        val px = heights()
        val topH = px.top / density.toDouble()
        val bottomH = px.bottom / density.toDouble()
        val top = addressBarPosition == "top"
        val shell = JSONArray()
        // A sheet covers the window, the switcher all but the bars; the bars are always the
        // shell's, and the suggestions and a page's notice while they show.
        // A page's dialog covers the whole window too, and the shell's own question.
        if (sheet.isNotEmpty() || dialogShown != null || confirmShown != null || leavingShown != null) {
            shell.put(rect(0.0, 0.0, w, h))
        } else {
            if (topH > 0) shell.put(rect(0.0, 0.0, w, topH))
            if (bottomH > 0) shell.put(rect(0.0, h - bottomH, w, bottomH))
            if (suggestions.visibility == VISIBLE && suggestions.height > 0) {
                val sh = suggestions.height / density.toDouble()
                shell.put(rect(0.0, if (top) topH else h - bottomH - sh, w, sh))
            }
            if (notice.visibility == VISIBLE || newTabPage.visibility == VISIBLE) shell.put(rect(0.0, topH, w, h - topH - bottomH))
            if (downloadBar.visibility == VISIBLE && downloadBar.height > 0) {
                shell.put(rect(downloadBar.left / density.toDouble(), downloadBar.top / density.toDouble(),
                    downloadBar.width / density.toDouble(), downloadBar.height / density.toDouble()))
            }
        }
        val tabsShown = JSONArray()
        if (active != 0L) {
            tabsShown.put(JSONObject().put("tab", active).put("rect", rect(0.0, topH, w, h - topH - bottomH)))
        }
        val msg = JSONObject()
            .put("t", "layout")
            .put("shell", shell)
            .put("controls", JSONArray())
            .put("drag", JSONArray())
            .put("tabs", tabsShown)
            .put("viewW", w)
            .put("viewH", h)
            .put("frame", 0)
            .put("foot", if (toolbarAtFoot()) behind.footColour(palette) else "")
        val json = msg.toString()
        if (json != lastLayout) {
            lastLayout = json
            layoutShows = active
            sender.send(json)
        }
        if (!shown) {
            shown = true
            send(JSONObject().put("t", "shown"))
            // Started on an empty tab, the new tab shows whole, its New tab in the bar, with no
            // keyboard: the address takes it on a tap or Go's focusAddressBar, as in the web
            // shell (docs/ux-guide.md, "Starting on a new tab brings up no keyboard"). The shell
            // holds the focus, so Android gives none to the address as its first field.
            if (activeTab()?.optString("url").isNullOrEmpty()) {
                if (address.hasFocus()) address.clearFocus()
                focus()
            } else focusPage()
        }
    }

    private fun rect(x: Double, y: Double, w: Double, h: Double) =
        JSONObject().put("x", x).put("y", y).put("w", w).put("h", h)

    // MARK: Helpers

    private fun send(msg: JSONObject) = sender.send(msg.toString())

    /** A tab's address as a link to copy, share or edit: a document's is a file's, and none. */
    private fun linkOf(tab: JSONObject?): String = if (tab == null || tab.optBoolean("document")) "" else tab.optString("url")

    /** The field's text at rest, as the web shell's: a site's whole address with its host by
     * its name, or with siteOnly the host alone, www. kept; any other address as it is. */
    private fun host(url: String): String {
        if (url.isEmpty()) return ""
        val u = android.net.Uri.parse(url)
        return if ((u.scheme == "http" || u.scheme == "https") && u.host != null) {
            if (siteOnly) siteOf(url) ?: url else SiteNames.shown(url)
        } else {
            url
        }
    }

    /**
     * The address field. Empty, it says it is empty, as the web shell's field does, rather than
     * giving its hint as its text, as an EditText does; the hint stays its hint.
     */
    private class AddressField(context: Context) : EditText(context) {
        /**
         * Not being edited, the field draws its address itself, in parts and cut as the web
         * Mobile shell's is, and the status word beside it stays whole. A TextView ellipsizes
         * only text it can't edit, and colours none of it without spans; its text stays whole,
         * for TalkBack, Copy and the drivers. While editing, the field scrolls as before.
         */
        var atRest = false
            set(v) { if (field != v) { field = v; invalidate() } }

        /**
         * A site's address at rest, drawn in its parts (docs/ux-guide.md, "The address at rest"):
         * the host in the text's ink, the scheme and the rest muted. The rest gives way first,
         * cut at its end, then the scheme; a host wider than the pill is cut from its start, so
         * its end, which names who owns it, always shows. Null for any other address, which
         * is cut at its end.
         */
        var parts: SiteNames.Parts? = null
            set(v) { if (field != v) { field = v; invalidate() } }
        var muted = 0
            set(v) { if (field != v) { field = v; invalidate() } }

        /**
         * The rest of the address that what is typed completes to, drawn after the caret as if
         * selected and never put in the field's text (docs/ux-guide.md, "Completing an address"):
         * the keyboard holds what it composes as its own, and edits a completion it finds there.
         */
        var completion = ""
            set(v) {
                if (field == v) return
                val whole = text.toString() + v
                if (v.isNotEmpty() && !whole.equals(said, ignoreCase = true)) announceForAccessibility("Completes to $whole")
                said = if (v.isEmpty()) "" else whole
                field = v
                drew = drawn.isNotEmpty()
                invalidate()
            }
        private var said = ""
        var wash = 0
        var onTake = {}
        var onDrawn = {}
        private var drew = false
        private var taking = false
        // False while TextView's constructor runs, which moves the selection before any of these is set.
        private var made = false
        init { made = true }

        /** The completion while it shows: only with the caret at the end of what is typed. */
        val drawn: String
            get() = if (!atRest && selectionStart == text.length && selectionEnd == text.length) completion else ""

        override fun onSelectionChanged(start: Int, end: Int) {
            super.onSelectionChanged(start, end)
            if (!made || (drawn.isNotEmpty()) == drew) return
            drew = !drew
            invalidate()
            onDrawn()
        }

        // Where the completion starts, and as much of it as fits: what is typed stays in view.
        private fun completionAt() = compoundPaddingLeft + (layout?.getPrimaryHorizontal(text.length) ?: 0f)
        private fun completionCut(): CharSequence {
            val room = scrollX + width - compoundPaddingRight - completionAt()
            return if (room <= 0) "" else android.text.TextUtils.ellipsize(drawn, paint, room, android.text.TextUtils.TruncateAt.END)
        }

        // A tap on the completion takes it, as text with the caret at its end.
        @SuppressLint("ClickableViewAccessibility")
        override fun onTouchEvent(e: MotionEvent): Boolean {
            fun on(): Boolean {
                val cut = completionCut()
                val x = e.x + scrollX - completionAt()
                return cut.isNotEmpty() && x >= 0 && x <= paint.measureText(cut, 0, cut.length)
            }
            if (e.actionMasked == MotionEvent.ACTION_DOWN) taking = on()
            if (!taking) return super.onTouchEvent(e)
            if (e.actionMasked == MotionEvent.ACTION_UP && on()) onTake()
            return true
        }

        override fun onDraw(canvas: android.graphics.Canvas) {
            val cut = completionCut()
            if (cut.isNotEmpty()) {
                val at = completionAt()
                val line = (scrollY + baseline).toFloat()
                paint.color = wash
                canvas.drawRect(at, line + paint.fontMetrics.ascent, at + paint.measureText(cut, 0, cut.length), line + paint.fontMetrics.descent, paint)
                paint.color = currentTextColor
                canvas.drawText(cut, 0, cut.length, at, line, paint)
            }
            val room = (width - compoundPaddingLeft - compoundPaddingRight).toFloat()
            // Plain words, not the field's own text: its spans would be copied with it, and
            // the field's watchers among them would ask for another draw from each draw.
            val words = text.toString()
            val x = (scrollX + compoundPaddingLeft).toFloat()
            val y = (scrollY + baseline).toFloat()
            val p = parts
            if (atRest && p != null && room > 0) {
                val start = android.text.TextUtils.TruncateAt.START
                if (paint.measureText(p.host) > room) {
                    val cut = android.text.TextUtils.ellipsize(p.host, paint, room, start)
                    paint.color = currentTextColor
                    canvas.drawText(cut, 0, cut.length, x, y, paint)
                    return
                }
                // The rest gives way first, then the scheme, whole: with no room for the scheme
                // and the host, both the scheme and the rest go, as the web shells' do.
                var left = room - paint.measureText(p.host)
                val lean = p.lead.isNotEmpty() && paint.measureText(p.lead) > left
                val lead = if (lean) "" else p.lead
                left -= paint.measureText(lead)
                val rest = if (lean) "" else android.text.TextUtils.ellipsize(p.rest, paint, left, android.text.TextUtils.TruncateAt.END)
                var at = x
                for ((piece, ink) in listOf(lead to muted, p.host to currentTextColor, rest.toString() to muted)) {
                    if (piece.isEmpty()) continue
                    paint.color = ink
                    canvas.drawText(piece, at, y, paint)
                    at += paint.measureText(piece)
                }
                return
            }
            if (atRest && words.isNotEmpty() && room > 0 && paint.measureText(words) > room) {
                val cut = android.text.TextUtils.ellipsize(words, paint, room, android.text.TextUtils.TruncateAt.END)
                paint.color = currentTextColor
                canvas.drawText(cut, 0, cut.length, x, y, paint)
                return
            }
            super.onDraw(canvas)
        }

        override fun onInitializeAccessibilityNodeInfo(info: android.view.accessibility.AccessibilityNodeInfo) {
            super.onInitializeAccessibilityNodeInfo(info)
            if (text.isEmpty()) {
                info.text = ""
                info.isShowingHintText = false
                info.hintText = hint
            } else if (drawn.isNotEmpty()) {
                info.text = text.toString() + drawn
                info.setTextSelection(text.length, text.length + drawn.length)
            }
        }
    }

    // The address pill. While its content is off its place, sideways or switching, or a name
    // is coming in, its inner edges fade over 16dp, so one name fades out at an edge as the
    // other fades in, where the pill cut them off; its surface, drawn before, stays solid. The
    // web bar's .slide.sliding does the same (Toolbar.svelte).
    private inner class Pill(context: Context) : FrameLayout(context) {
        private val edge = Paint().apply { xfermode = android.graphics.PorterDuffXfermode(android.graphics.PorterDuff.Mode.DST_OUT) }
        override fun dispatchDraw(canvas: Canvas) {
            val sliding = (childCount > 0 && getChildAt(0).translationX != 0f) || incoming.visibility == VISIBLE
            if (!sliding || width == 0) return super.dispatchDraw(canvas)
            val f = dpf(16)
            val w = width.toFloat()
            val h = height.toFloat()
            val layer = canvas.saveLayer(0f, 0f, w, h, null)
            super.dispatchDraw(canvas)
            edge.shader = android.graphics.LinearGradient(0f, 0f, f, 0f, android.graphics.Color.BLACK, android.graphics.Color.TRANSPARENT, android.graphics.Shader.TileMode.CLAMP)
            canvas.drawRect(0f, 0f, f, h, edge)
            edge.shader = android.graphics.LinearGradient(w - f, 0f, w, 0f, android.graphics.Color.TRANSPARENT, android.graphics.Color.BLACK, android.graphics.Shader.TileMode.CLAMP)
            canvas.drawRect(w - f, 0f, w, h, edge)
            canvas.restoreToCount(layer)
        }
    }

    /**
     * The bar: a swipe sideways along it goes to the tab before or after; a swipe up along the
     * bar at the foot opens the switcher, and a drag down along the bar on top reloads. Each
     * shows how far it has gone (docs/ux-guide.md, "Swipes and drags"; the web shell's
     * Toolbar.svelte): sideways, the pill's content follows the finger and the next tab's name
     * comes in from that side, armed at 48dp; up, the bars at the foot rise, a third as fast
     * past 40dp, where the count is pressed; down, a reload chip comes from under the bar on top
     * at half the finger's speed, its ring closing by 40dp, where it fills with the accent.
     * With no tab that way, sideways follows a third as fast and never arms.
     */
    private inner class Toolbar(context: Context) : Bar(context) {
        val gesture = SwipeAway(
            this,
            ways = {
                if (editing || tabsTyping) emptyList()
                else listOf("sideways") + when {
                    addressBarPosition == "top" -> if (activeTab()?.optString("url").isNullOrEmpty() || !activeTab()?.optString("page").isNullOrEmpty()) emptyList() else listOf("down")
                    sheet != "switcher" -> listOf("up")
                    else -> emptyList()
                }
            },
            close = { w, d -> barClose(w, d) },
            follow = false,
            // Sideways with no tab that way it never arms.
            reach = { if (it != "sideways") dpf(40) else if (beside(if (side < 0) 1 else -1) != null) dpf(48) else Float.MAX_VALUE },
            progress = { w, d -> barProgress(w, d) },
            armed = { w, on -> barArmed(w, on) },
            back = { barBack() },
        )

        override fun onInterceptTouchEvent(e: MotionEvent) = gesture.onIntercept(e)

        @SuppressLint("ClickableViewAccessibility")
        override fun onTouchEvent(e: MotionEvent) = gesture.onTouch(e)
    }

    // The bar's drags as they go: how far sideways, up and down, and which is armed.
    private var side = 0f
    private var lit = ""
    // While a switch slides: its way, -1 or 1, and the tab it leaves, to clear once it has.
    private var switching = 0
    private var switchedFrom = 0L

    private fun nameOf(t: JSONObject): String {
        val url = t.optString("url")
        if (t.optString("page").isNotEmpty() || url.isEmpty()) return t.optString("title").ifEmpty { "New tab" }
        return siteOf(url) ?: url
    }

    private fun barProgress(way: String, d: Float) {
        when (way) {
            "sideways" -> {
                val by = if (d < 0) 1 else -1
                val next = beside(by)
                side = if (next != null) d else d / 3
                slideTo(side)
                if (next != null) {
                    if (incoming.visibility != VISIBLE) incoming.setTextColor(palette.muted)
                    incoming.text = nameOf(next)
                    incoming.visibility = VISIBLE
                    // From the left it starts its own width off, which is its name's, measured now:
                    // its layout comes a frame after its text.
                    val wide = minOf(pill.width.toFloat(), incoming.paint.measureText(incoming.text.toString()) + incoming.paddingLeft + incoming.paddingRight)
                    incoming.translationX = (if (d < 0) pill.width.toFloat() else -wide) + side
                    incoming.alpha = minOf(1f, abs(d) / dpf(48))
                } else {
                    incoming.visibility = INVISIBLE
                }
            }
            "up" -> {
                val up = maxOf(0f, d)
                bottomStack.translationY = -(minOf(up, dpf(40)) + maxOf(0f, up - dpf(40)) / 3)
            }
            else -> pullChip.pulled(maxOf(0f, d), topStack.height)
        }
    }

    private fun slideTo(x: Float) {
        for (v in listOf(pill.getChildAt(0), ours, tabsRow)) v.translationX = x
        // A child's move alone doesn't draw the pill again, and its edges fade only as it draws.
        pill.invalidate()
    }

    private fun barArmed(way: String, on: Boolean) {
        val now = on && (way != "sideways" || beside(if (side < 0) 1 else -1) != null)
        lit = if (now) way else ""
        when (way) {
            "sideways" -> {
                for (v in listOf(pill.getChildAt(0), ours, tabsRow)) v.animate().alpha(if (now) 0.5f else 1f).setDuration(100).start()
                android.animation.ObjectAnimator.ofArgb(incoming, "textColor", incoming.currentTextColor, if (now) palette.text else palette.muted).setDuration(100).start()
            }
            "up" -> {
                count.isSelected = now || sheet == "switcher"
                count.invalidate()
            }
            else -> pullChip.armed = now
        }
    }

    // Let go short, or done: everything the drags moved eases back.
    private fun barBack() {
        val ms = Motion.ms(context)
        if (lit == "up") barArmed("up", false)
        if (lit == "sideways") barArmed("sideways", false)
        lit = ""
        side = 0f
        for (v in listOf(pill.getChildAt(0), ours, tabsRow)) v.animate().translationX(0f).alpha(1f).setDuration(ms).setInterpolator(Motion.ease).start()
        incoming.animate().alpha(0f).setDuration(ms).withEndAction { incoming.visibility = INVISIBLE }.start()
        bottomStack.animate().translationY(0f).setDuration(ms).setInterpolator(Motion.ease).start()
        pullChip.away()
    }

    private fun barClose(way: String, d: Float) {
        address.clearFocus()
        tabsField.clearFocus()
        val ms = Motion.ms(context)
        when (way) {
            "sideways" -> {
                val by = if (d < 0) 1 else -1
                if (beside(by) == null) return barBack()
                if (ms == 0L) return swipe(by)
                switching = by
                switchedFrom = active
                lit = ""
                val w = pill.width.toFloat()
                for (v in listOf(pill.getChildAt(0), ours, tabsRow)) v.animate().translationX(-by * w).alpha(0.5f).setDuration(ms).setInterpolator(Motion.ease).start()
                incoming.setTextColor(palette.text)
                incoming.animate().translationX(0f).alpha(1f).setDuration(ms).setInterpolator(Motion.ease).withEndAction { swipe(by) }.start()
                // Should the tab not change, as when it went meanwhile.
                postDelayed({ if (switching != 0) switched() }, 1000)
            }
            "up" -> {
                if (sheet != "switcher") open("switcher")
                barBack()
            }
            else -> {
                send(JSONObject().put("t", "reload"))
                pullChip.spin()
            }
        }
    }

    // The new tab's own content has come, or it never will: the pill is the tab's again.
    private fun switched() {
        switching = 0
        side = 0f
        for (v in listOf(pill.getChildAt(0), ours, tabsRow)) {
            v.animate().cancel()
            v.translationX = 0f
            v.alpha = 1f
        }
        incoming.animate().cancel()
        incoming.visibility = INVISIBLE
    }

    /**
     * Pull to reload's chip: a 32dp round chip under the bar on top, drawn under it, so it
     * comes from beneath; the reload icon, and a ring that closes as the drag nears 40dp.
     * Armed, it is filled with the accent and the icon is white; let go armed, the icon turns
     * once and the chip goes back up.
     */
    private inner class PullChip(context: Context) : View(context) {
        private var pull = 0f
        private var spinning = 0f
        var armed = false
            set(v) {
                field = v
                invalidate()
            }
        private val paint = Paint(Paint.ANTI_ALIAS_FLAG)

        fun pulled(d: Float, under: Int) {
            pull = d
            animate().cancel()
            alpha = 1f
            visibility = VISIBLE
            translationY = under + minOf(d / 2, dpf(48)) - dpf(32)
            invalidate()
        }

        fun spin() {
            val ms = Motion.ms(context)
            if (ms == 0L) return away()
            android.animation.ValueAnimator.ofFloat(0f, 360f).apply {
                duration = 3 * ms
                interpolator = Motion.ease
                addUpdateListener { spinning = it.animatedValue as Float; invalidate() }
                doOnEnd { spinning = 0f; away() }
                start()
            }
        }

        fun away() {
            if (visibility != VISIBLE) return
            armed = false
            val ms = Motion.ms(context)
            animate().translationY(topStack.height - dpf(32)).alpha(0f).setDuration(ms).setInterpolator(Motion.ease)
                .withEndAction { visibility = INVISIBLE; pull = 0f }.start()
        }

        override fun onDraw(canvas: Canvas) {
            val c = width / 2f
            val r = dpf(16)
            paint.style = Paint.Style.FILL
            paint.color = if (armed || spinning > 0) palette.accentFill else palette.surface
            canvas.drawCircle(c, c, r, paint)
            paint.style = Paint.Style.STROKE
            paint.strokeWidth = dpf(1)
            paint.color = palette.line
            if (!armed && spinning == 0f) canvas.drawCircle(c, c, r - dpf(0.5), paint)
            paint.strokeWidth = dpf(2)
            paint.color = palette.accent
            val ring = dpf(13)
            if (!armed && spinning == 0f) canvas.drawArc(c - ring, c - ring, c + ring, c + ring, -90f, 360f * minOf(1f, pull / dpf(40)), false, paint)
            canvas.save()
            canvas.rotate(spinning, c, c)
            Icons.draw(canvas, "reload", if (armed || spinning > 0) palette.onAccent else palette.icon, dpf(18), c, c, false)
            canvas.restore()
        }
    }

    private fun android.animation.Animator.doOnEnd(then: () -> Unit) = addListener(object : android.animation.AnimatorListenerAdapter() {
        override fun onAnimationEnd(a: android.animation.Animator) = then()
    })

    /** The tab count: a rounded square with the number of tabs, :D past 99, as Chrome has it;
     *  filled with the accent, pressed, while the switcher is open. */
    private inner class CountButton(context: Context) : IconButton(context, "", "Tabs") {
        var count = 0
            set(v) { field = v; invalidate() }

        private val box = Paint(Paint.ANTI_ALIAS_FLAG).apply { style = Paint.Style.STROKE }
        private val digits = Paint(Paint.ANTI_ALIAS_FLAG).apply {
            textAlign = Paint.Align.CENTER
            typeface = Typeface.create(Typeface.DEFAULT, Typeface.BOLD)
        }

        override fun drawIcon(canvas: Canvas, color: Int) {
            val side = dpf(20)
            val cx = width / 2f
            val cy = height / 2f
            box.color = if (isSelected) palette.accentFill else color
            box.style = if (isSelected) Paint.Style.FILL_AND_STROKE else Paint.Style.STROKE
            box.strokeWidth = dpf(1.5)
            canvas.drawRoundRect(cx - side / 2, cy - side / 2, cx + side / 2, cy + side / 2, dpf(5), dpf(5), box)
            digits.color = if (isSelected) palette.onAccent else color
            digits.textSize = dpf(11)
            canvas.drawText(if (count > 99) ":D" else count.toString(), cx, cy - (digits.descent() + digits.ascent()) / 2, digits)
        }
    }

    /** The root, to the driver: the native shell, as a page's WebView is to it a web one. */
    override fun getAccessibilityClassName(): CharSequence = "dev.projectb.browser.NativeShell"
}
