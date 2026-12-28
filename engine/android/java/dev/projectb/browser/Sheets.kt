package dev.projectb.browser

import android.content.Context
import android.graphics.drawable.GradientDrawable
import android.text.InputType
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.view.inputmethod.EditorInfo
import android.widget.EditText
import android.widget.LinearLayout
import android.widget.TextView
import org.json.JSONObject

// The native Mobile shell's sheets, each the web Mobile shell's (GroupSheet, CardMenu,
// LinkSheet), drawn into a Sheet's content.

private fun dot(context: Context, palette: Palette, color: String, size: Int) = View(context).apply {
    background = GradientDrawable().apply { shape = GradientDrawable.OVAL; setColor(palette.item(color)) }
    minimumWidth = size
}

private fun head(context: Context, palette: Palette, text: String, sub: String? = null): View {
    // As the web shell's: a name alone is muted, a name over an address is the name in bold
    // over the muted address, and a hairline parts either from the rows.
    val outer = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    val box = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    box.setPadding(box.dp(20), 0, box.dp(20), box.dp(8))
    if (text.isNotEmpty()) box.addView(
        if (sub != null) label(context, 14f, palette.text, bold = true).apply { this.text = text }
        else label(context, 12f, palette.muted).apply { this.text = text })
    if (sub != null) box.addView(label(context, 12f, palette.muted).apply { this.text = sub })
    outer.addView(box)
    outer.addView(hairline(context, palette))
    return outer
}

/**
 * A group's sheet, as the web shell's GroupSheet and Chromium's: one 48dp line on top, the
 * group's colour, its name, + for a new tab in it and ⋮; then its tabs. A tap on the name renames
 * it in place, saved on Enter or on leaving the field; an unnamed group reads how many tabs it
 * has, muted. ⋮ opens a small menu over the sheet: Rename, Colour (the seven hues in a row),
 * Ungroup and Close group, which Go asks about first. The tabs follow the
 * switcher's view: 48dp rows, each its tile, title and a muted ×, or, as cards, the switcher's
 * cards two across. A tap on a tab goes there, its × closes it.
 */
fun groupSheet(s: Sheet, palette: Palette, group: JSONObject, members: List<JSONObject>, cards: Boolean,
               change: (JSONObject) -> Unit, pick: (Long) -> Unit, closeTab: (Long) -> Unit,
               newTab: () -> Unit, ungroup: () -> Unit, closeGroup: () -> Unit) {
    val context = s.context
    val c = s.content
    val head = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL }
    head.setPadding(head.dp(20), 0, head.dp(4), 0)
    head.addView(dot(context, palette, group.optString("color"), head.dp(14)), LinearLayout.LayoutParams(head.dp(14), head.dp(14)).apply { marginEnd = head.dp(14) })
    val unnamed = group.optString("name").isEmpty()
    val named = Switcher.groupLabel(group)
    val shown = label(context, 16f, if (unnamed) palette.muted else palette.text, bold = !unnamed).apply {
        text = named
        gravity = Gravity.CENTER_VERTICAL
        isClickable = true
    }
    asButton(shown, "Rename group $named")
    val field = EditText(context).apply {
        hint = "Name"
        contentDescription = "Group name"
        setSingleLine(true)
        setTextSize(TypedValue.COMPLEX_UNIT_DIP, 16f)
        setTextColor(palette.text)
        inAccent(palette)
        setHintTextColor(palette.muted)
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
        imeOptions = EditorInfo.IME_ACTION_DONE
        // The field being edited: underlined in the accent, in the name's place.
        background = GradientDrawable().apply { setColor(palette.surface) }
        foreground = object : android.graphics.drawable.ColorDrawable(palette.accent) {
            override fun draw(canvas: android.graphics.Canvas) {
                canvas.save()
                canvas.clipRect(bounds.left, bounds.bottom - dp(2), bounds.right, bounds.bottom)
                super.draw(canvas)
                canvas.restore()
            }
        }
        setPadding(0, 0, 0, 0)
        visibility = View.GONE
        setOnFocusChangeListener { _, has ->
            if (has) return@setOnFocusChangeListener
            val now = text.toString().trim()
            visibility = View.GONE
            shown.visibility = View.VISIBLE
            if (now != group.optString("name")) change(JSONObject().put("name", now))
        }
    }
    onEnter(field) { field.clearFocus() }
    fun rename() {
        shown.visibility = View.GONE
        field.visibility = View.VISIBLE
        field.setText(group.optString("name"))
        field.requestFocus()
        field.selectAll()
        field.post {
            (context.getSystemService(Context.INPUT_METHOD_SERVICE) as android.view.inputmethod.InputMethodManager).showSoftInput(field, 0)
        }
    }
    shown.setOnClickListener { rename() }
    head.addView(shown, LinearLayout.LayoutParams(0, head.dp(48), 1f))
    head.addView(field, LinearLayout.LayoutParams(0, head.dp(48), 1f))
    head.addView(IconButton(context, "plus", "New tab in group").apply {
        ink = palette.accent; press = palette.press
        setOnClickListener { newTab() }
    }, LinearLayout.LayoutParams(head.dp(48), head.dp(48)))
    val more = IconButton(context, "more", "Group options").apply { ink = palette.icon; press = palette.press }
    head.addView(more, LinearLayout.LayoutParams(head.dp(48), head.dp(48)))
    c.addView(head)
    c.addView(hairline(context, palette))

    // ⋮'s menu: over the sheet at ⋮'s corner, a tap outside it closing it. It is the shell's
    // own view, not a popup window, so it is in the shell's screen as the rest of the sheet is.
    more.setOnClickListener {
        // Raised over the sheet's own panel, which has an elevation of its own and would
        // otherwise draw over the menu's lower half.
        val shade = android.widget.FrameLayout(context).apply { isClickable = true; translationZ = dpf(24) }
        val menu = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            background = rounded(palette.surface, dpf(12))
            elevation = dpf(8)
            isClickable = true
            setPadding(0, dp(8), 0, dp(8))
            contentDescription = "Group options"
        }
        val shut = { s.removeView(shade) }
        shade.setOnClickListener { shut() }
        val first = sheetRow(context, palette, null, "Rename") { shut(); rename() }
        menu.addView(first)
        // A layer over the sheet: a screen reader goes to its first row, and not behind it.
        shade.addOnAttachStateChangeListener(object : View.OnAttachStateChangeListener {
            private var over: Over? = null
            override fun onViewAttachedToWindow(v: View) {
                over = Over.of(v).also { it.opened(v) { first } }
            }
            override fun onViewDetachedFromWindow(v: View) {
                over?.closed(v)
                over = null
            }
        })
        menu.addView(label(context, 14f, palette.text).apply {
            text = "Colour"
            setPadding(dp(16), dp(12), dp(16), 0)
        })
        val swatches = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL }
        swatches.setPadding(swatches.dp(8), 0, swatches.dp(8), 0)
        for (hue in palette.hues) {
            val color = hue.color
            val chosen = group.optString("color") == color
            val sw = object : View(context) {
                private val paint = android.graphics.Paint(android.graphics.Paint.ANTI_ALIAS_FLAG)
                override fun onDraw(canvas: android.graphics.Canvas) {
                    paint.style = android.graphics.Paint.Style.FILL
                    paint.color = palette.item(color)
                    // A 24dp dot in its 48dp target, the group's ringed in its own colour.
                    canvas.drawCircle(width / 2f, height / 2f, dpf(12), paint)
                    if (chosen) {
                        paint.style = android.graphics.Paint.Style.STROKE
                        paint.strokeWidth = dpf(2)
                        canvas.drawCircle(width / 2f, height / 2f, dpf(15), paint)
                    }
                }
            }
            sw.isClickable = true
            sw.isSelected = chosen
            sw.contentDescription = hue.name
            sw.setOnClickListener { shut(); change(JSONObject().put("color", color)) }
            swatches.addView(sw, LinearLayout.LayoutParams(swatches.dp(48), swatches.dp(48)))
        }
        menu.addView(swatches)
        menu.addView(View(context).apply { setBackgroundColor(palette.line) },
            LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1).apply { topMargin = menu.dp(4); bottomMargin = menu.dp(4) })
        menu.addView(sheetRow(context, palette, null, "Ungroup") { shut(); ungroup() })
        menu.addView(sheetRow(context, palette, null, if (members.size == 1) "Close group" else "Close group…") { shut(); closeGroup() })
        // As wide as its row of seven hues, as the web shell's: its rows would fill the screen.
        shade.addView(menu, android.widget.FrameLayout.LayoutParams(menu.dp(8 + 7 * 48 + 8), android.widget.FrameLayout.LayoutParams.WRAP_CONTENT))
        s.addView(shade, android.widget.FrameLayout.LayoutParams(android.widget.FrameLayout.LayoutParams.MATCH_PARENT, android.widget.FrameLayout.LayoutParams.MATCH_PARENT))
        menu.visibility = View.INVISIBLE
        menu.post {
            val at = IntArray(2).also { more.getLocationInWindow(it) }
            val base = IntArray(2).also { s.getLocationInWindow(it) }
            menu.x = (at[0] - base[0] + more.width + menu.dp(4) - menu.width).toFloat().coerceAtLeast(menu.dpf(8))
            menu.y = (at[1] - base[1] + more.height - menu.height).toFloat().coerceAtLeast(menu.dpf(8))
            menu.visibility = View.VISIBLE
        }
    }

    if (cards) {
        // The switcher's cards, two across: each its title and ×, then its favicon on its tint.
        val grid = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
        grid.setPadding(grid.dp(12), grid.dp(12), grid.dp(12), 0)
        for (pair in members.chunked(2)) {
            val line = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL }
            for ((i, tab) in pair.withIndex()) {
                val id = tab.getLong("id")
                val card = LinearLayout(context).apply {
                    orientation = LinearLayout.VERTICAL
                    background = rounded(palette.surface, dpf(12), palette.line, dp(1))
                    clipToOutline = true
                    isClickable = true
                    setOnClickListener { pick(id) }
                }
                asButton(card, tabLabel(tab))
                val top = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL }
                top.setPadding(top.dp(12), 0, 0, 0)
                top.addView(label(context, 13f, palette.text, bold = true).apply { text = tabLabel(tab) }, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
                top.addView(IconButton(context, "close", "Close ${tabLabel(tab)}").apply {
                    ink = palette.icon; press = palette.press; iconSize = 16f
                    setOnClickListener { closeTab(id) }
                }, LinearLayout.LayoutParams(top.dp(48), top.dp(48)))
                card.addView(top)
                val body = object : android.widget.FrameLayout(context) {
                    // 3:4, as the web card's.
                    override fun onMeasure(w: Int, h: Int) {
                        super.onMeasure(w, MeasureSpec.makeMeasureSpec(MeasureSpec.getSize(w) * 4 / 3, MeasureSpec.EXACTLY))
                    }
                }.apply { background = rounded(palette.bar, dpf(8)) }
                body.addView(FaviconView(context, palette, 32f).apply { set(tab) }, android.widget.FrameLayout.LayoutParams(android.widget.FrameLayout.LayoutParams.MATCH_PARENT, android.widget.FrameLayout.LayoutParams.MATCH_PARENT))
                card.addView(body, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply {
                    marginStart = card.dp(8); marginEnd = card.dp(8); bottomMargin = card.dp(8)
                })
                line.addView(card, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f).apply { if (i == 1) marginStart = line.dp(12) })
            }
            if (pair.size == 1) line.addView(View(context), LinearLayout.LayoutParams(0, 0, 1f).apply { marginStart = line.dp(12) })
            grid.addView(line, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { bottomMargin = grid.dp(12) })
        }
        c.addView(grid)
    } else {
        for ((i, tab) in members.withIndex()) {
            val id = tab.getLong("id")
            if (i > 0) c.addView(hairline(context, palette))
            val r = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL }
            r.setPadding(r.dp(20), 0, 0, 0)
            val go = LinearLayout(context).apply {
                orientation = LinearLayout.HORIZONTAL
                gravity = Gravity.CENTER_VERTICAL
                isClickable = true
                setOnClickListener { pick(id) }
                // Its sound badge hangs past the icon's corner.
                clipChildren = false
            }
            go.addView(FaviconView(context, palette, 24f).apply { badge = palette.surface; set(tab) }, LinearLayout.LayoutParams(go.dp(24), go.dp(24)).apply { marginEnd = go.dp(14) })
            go.addView(label(context, 14f, palette.text).apply { text = tabLabel(tab) }, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
            asButton(go, withSound(tabLabel(tab), tab))
            r.addView(go, LinearLayout.LayoutParams(0, r.dp(48), 1f))
            r.addView(IconButton(context, "close", "Close ${tabLabel(tab)}").apply {
                ink = palette.muted; press = palette.press; iconSize = 16f
                setOnClickListener { closeTab(id) }
            }, LinearLayout.LayoutParams(r.dp(48), r.dp(48)))
            c.addView(r)
        }
    }
}

/**
 * A card's menu, from a long press on it in the switcher: Mute Tab while it plays or is muted, Add to group, which lists the groups
 * of its workspace and New group, Remove from group while it is in one, and Close.
 */
fun cardMenu(s: Sheet, palette: Palette, tab: JSONObject, inGroup: Boolean, groups: List<JSONObject>, rename: (String) -> Unit,
             mute: () -> Unit, add: (String) -> Unit, newGroup: () -> Unit, remove: () -> Unit, close: () -> Unit) {
    val context = s.context
    val c = s.content
    c.addView(head(context, palette, tabLabel(tab)))
    if (tab.optString("url").isNotEmpty()) c.addView(heldRow(s, palette, HeldRow("edit", "Rename", name = tabLabel(tab), empty = tab.optString("title"), run = rename)))
    if (soundOf(tab).isNotEmpty()) {
        val muted = tab.optBoolean("muted")
        c.addView(sheetRow(context, palette, if (muted) "sound" else "muted", if (muted) "Unmute Tab" else "Mute Tab") { mute() })
    }
    c.addView(sheetRow(context, palette, "group", "Add to group", "chevron") {
        c.removeAllViews()
        c.addView(head(context, palette, tabLabel(tab)))
        for (g in groups) {
            c.addView(sheetRow(context, palette, null, Switcher.groupLabel(g)) { add(g.getString("id")) }.also { row ->
                (row as LinearLayout).addView(dot(context, palette, g.optString("color"), row.dp(10)), 0,
                    LinearLayout.LayoutParams(row.dp(10), row.dp(10)).apply { marginEnd = row.dp(16) })
            })
        }
        c.addView(sheetRow(context, palette, "plus", "New group") { newGroup() })
    })
    if (inGroup) c.addView(sheetRow(context, palette, "tab", "Remove from group") { remove() })
    c.addView(sheetRow(context, palette, "close", "Close") { close() })
}

/**
 * What a long press on a link or an image in the page offers, the web shell's LinkSheet in the
 * dense phone sheet (docs/design-system.md, On a phone): a one-line head, the image's picture
 * beside it once Go has it, the most used actions as a row of tiles, the rest as rows. A link
 * gets New tab, In group, Copy link, Download and Share; an image New tab, Copy image, Download
 * and Share; a linked image both, under a hairline. Opening is the shell's own, behind; the rest
 * are Go's actions, shown when Go offers them, which choose runs.
 */
fun linkSheet(s: Sheet, palette: Palette, menu: JSONObject, workspaces: List<JSONObject>,
              open: (JSONObject) -> Unit, choose: (String) -> Unit,
              copy: (String) -> Unit = {}, extra: List<HeldRow> = emptyList()) {
    val context = s.context
    val c = s.content
    val link = menu.optString("link")
    val src = if (menu.optString("media") == "image") menu.optString("src") else ""
    val offered = HashSet<String>()
    menu.optJSONArray("actions")?.let { for (i in 0 until it.length()) offered.add(it.getJSONObject(i).optString("id")) }
    val bare = { u: String -> u.replace(Regex("^https?://(www\\.)?"), "") }
    val address = bare(link.ifEmpty { src })
    val name = when {
        link.isNotEmpty() -> menu.optString("linkText").trim()
        else -> android.net.Uri.decode(src.substringBefore('?').substringBefore('#').substringAfterLast('/'))
    }
    // A tap on the head copies the address, as the head of Chrome's long press does.
    c.addView(linkHead(context, palette, if (src.isNotEmpty()) menu.optString("thumb") else null, name, address).apply {
        isClickable = true
        setOnClickListener { copy(link.ifEmpty { src }) }
        asButton(this, "Copy $address")
        background = android.graphics.drawable.StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_pressed), android.graphics.drawable.ColorDrawable(palette.press))
        }
    })

    class Item(val icon: String, val label: String, val run: () -> Unit)
    // A linked picture's two rows have the same words, so each says whose it is.
    fun tiles(items: List<Item>, divided: Boolean, heading: String?) {
        if (items.isEmpty()) return
        if (divided) c.addView(hairline(context, palette))
        if (heading != null) c.addView(label(context, 12f, palette.muted).apply {
            text = heading
            gravity = Gravity.BOTTOM
            setPadding(dp(16), 0, dp(16), 0)
            importantForAccessibility = View.IMPORTANT_FOR_ACCESSIBILITY_NO
        }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, c.dp(24)))
        val row = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER }
        row.setPadding(row.dp(4), row.dp(6), row.dp(4), row.dp(6))
        for (item in items) row.addView(tile(context, palette, item.icon, item.label, item.run),
            LinearLayout.LayoutParams(row.dp(76), row.dp(64)).apply { marginStart = row.dp(1); marginEnd = row.dp(1) })
        c.addView(row)
    }
    val linkTiles = listOfNotNull(
        if ("link.newTab" in offered) Item("tab", "New tab") { open(JSONObject().put("text", link).put("background", true)) } else null,
        if ("link.newTab" in offered) Item("group", "In group") {
            open(JSONObject().put("text", link).put("groupWith", menu.optLong("tab")).put("background", true))
        } else null,
        if ("link.copy" in offered) Item("copy", "Copy link") { choose("link.copy") } else null,
        if ("link.download" in offered) Item("download", "Download") { choose("link.download") } else null,
        if ("link.share" in offered) Item("share", "Share") { choose("link.share") } else null,
    )
    val imageTiles = listOfNotNull(
        if ("image.newTab" in offered) Item("tab", "New tab") { open(JSONObject().put("text", src).put("background", true)) } else null,
        if ("image.copy" in offered) Item("copy", "Copy image") { choose("image.copy") } else null,
        if ("image.download" in offered) Item("download", "Download") { choose("image.download") } else null,
        if ("image.share" in offered) Item("share", "Share") { choose("image.share") } else null,
    )
    val both = linkTiles.isNotEmpty() && imageTiles.isNotEmpty()
    tiles(linkTiles, false, if (both) "Link" else null)
    tiles(imageTiles, linkTiles.isNotEmpty(), if (both) "Image" else null)
    val rows = ArrayList<View>()
    if ("link.newTab" in offered && workspaces.size > 1) {
        rows.add(sheetRow(context, palette, "workspace", "Open in workspace", "chevron") {
            c.removeAllViews()
            c.addView(linkHead(context, palette, null, name, address))
            for (w in workspaces) {
                c.addView(sheetRow(context, palette, null, w.optString("name")) {
                    open(JSONObject().put("text", link).put("workspace", w.optString("id")).put("background", true))
                }.also { row ->
                    (row as LinearLayout).addView(dot(context, palette, w.optString("color", "#9aa0a6"), row.dp(10)), 0,
                        LinearLayout.LayoutParams(row.dp(10), row.dp(10)).apply { marginEnd = row.dp(16) })
                })
            }
        })
    }
    if ("link.copyText" in offered) rows.add(sheetRow(context, palette, "text", "Copy link text") { choose("link.copyText") })
    if ("image.copyAddress" in offered) rows.add(sheetRow(context, palette, "link", "Copy image address") { choose("image.copyAddress") })
    for (r in extra) rows.add(heldRow(s, palette, r))
    if (rows.isNotEmpty()) c.addView(hairline(context, palette))
    rows.forEach { c.addView(it) }
}

/**
 * A row of what a hold gives (docs/shells.md, What a hold gives): its icon, or a colour's dot;
 * its words, in --danger for one that removes; marked when it is the one chosen. A row with ask
 * asks first, its words the question and the row's the answer; one with name turns the sheet
 * into a field for a new name, which Save gives run. under is a line under its words, as what
 * Paste and go will open.
 */
class HeldRow(val icon: String?, val label: String, val danger: Boolean = false, val dot: String? = null,
              val current: Boolean = false, val ask: String? = null, val name: String? = null,
              val note: String? = null, val under: String? = null, val empty: String? = null, val run: (String) -> Unit)

private fun heldRow(s: Sheet, palette: Palette, r: HeldRow): View {
    val context = s.context
    val row = sheetRow(context, palette, r.icon, r.label, nameColor = if (r.danger) palette.danger else palette.text, note = r.note, under = r.under) {
        when {
            r.ask != null -> s.ask(Confirm(context, palette, r.ask, "", r.label, r.danger) { yes -> if (yes) r.run("") })
            r.name != null -> nameField(s, palette, r)
            else -> r.run("")
        }
    } as LinearLayout
    // A row that removes is red throughout, its icon with its words.
    if (r.danger) (0 until row.childCount).map { row.getChildAt(it) }.filterIsInstance<IconView>().forEach { it.color = palette.danger }
    if (r.dot != null) {
        row.addView(dot(context, palette, r.dot, row.dp(10)), 0, LinearLayout.LayoutParams(row.dp(10), row.dp(10)).apply {
            marginStart = row.dp(7); marginEnd = row.dp(23)
        })
    }
    if (r.current) {
        row.isSelected = true
        row.addView(label(context, 14f, palette.accent).apply { text = "✓" })
    }
    return row
}

/** A held thing's own rows, under its name, and its address under that when given. */
fun rowsSheet(s: Sheet, palette: Palette, name: String, rows: List<HeldRow>, sub: String? = null) {
    if (name.isNotEmpty()) s.content.addView(head(s.context, palette, name, sub))
    for (r in rows) s.content.addView(heldRow(s, palette, r))
}

// A new name, in the sheet's place: the field with the name now, all of it selected, then
// Cancel and Save; Enter saves too. An empty name or the same one saves nothing,
// but for a row with empty, which an empty name gives back: that stands in grey in the field.
private fun nameField(s: Sheet, palette: Palette, r: HeldRow) {
    val context = s.context
    val c = s.content
    c.removeAllViews()
    val field = EditText(context).apply {
        setText(r.name)
        hint = r.empty?.ifEmpty { null } ?: "Name"
        contentDescription = r.label
        setSingleLine(true)
        setTextSize(TypedValue.COMPLEX_UNIT_DIP, 14f)
        setTextColor(palette.text)
        inAccent(palette)
        setHintTextColor(palette.muted)
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
        imeOptions = EditorInfo.IME_ACTION_DONE
        background = rounded(palette.surface, dpf(8), palette.line, dp(1))
        setPadding(dp(12), 0, dp(12), 0)
    }
    var answered = false
    fun save() {
        if (answered) return
        answered = true
        val now = field.text.toString().trim()
        // Where empty is an answer, a name left as it was is said again.
        if (r.empty != null || now != r.name) r.run(now) else r.run("")
    }
    onEnter(field) { save() }
    val box = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    box.setPadding(box.dp(16), box.dp(8), box.dp(16), 0)
    box.addView(field, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, box.dp(48)))
    val answers = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.END }
    fun answer(text: String, run: () -> Unit) {
        val b = label(context, 14f, palette.text, bold = true).apply {
            this.text = text
            gravity = Gravity.CENTER
            setPadding(dp(16), 0, dp(16), 0)
            isClickable = true
            setOnClickListener { run() }
            background = android.graphics.drawable.StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_pressed), rounded(palette.press, dpf(8)))
            }
        }
        asButton(b, text)
        answers.addView(b, LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, answers.dp(48)))
    }
    answer("Cancel") { r.run(if (r.empty != null) r.name.orEmpty() else "") }
    answer("Save") { save() }
    box.addView(answers)
    c.addView(box)
    field.requestFocus()
    field.selectAll()
    field.post {
        (context.getSystemService(Context.INPUT_METHOD_SERVICE) as android.view.inputmethod.InputMethodManager)
            .showSoftInput(field, android.view.inputmethod.InputMethodManager.SHOW_IMPLICIT)
    }
}

/** The link sheet's one-line head: the picture of an image when there is one, then the name over the address. */
private fun linkHead(context: Context, palette: Palette, thumb: String?, name: String, address: String): View {
    val box = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL }
    box.setPadding(box.dp(16), 0, box.dp(16), box.dp(10))
    if (thumb != null) {
        val frame = android.widget.FrameLayout(context).apply {
            background = GradientDrawable().apply { cornerRadius = dpf(6); setColor(palette.bar) }
            clipToOutline = true
        }
        val picture = Favicons.of(thumb)
        if (picture != null) {
            frame.addView(android.widget.ImageView(context).apply {
                setImageBitmap(picture)
                scaleType = android.widget.ImageView.ScaleType.CENTER_CROP
            }, android.widget.FrameLayout.LayoutParams(-1, -1))
        } else {
            frame.addView(IconView(context, "image", palette.muted), android.widget.FrameLayout.LayoutParams(box.dp(24), box.dp(24), Gravity.CENTER))
        }
        box.addView(frame, LinearLayout.LayoutParams(box.dp(40), box.dp(40)).apply { marginEnd = box.dp(10) })
    }
    val words = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    if (name.isNotEmpty()) words.addView(label(context, 14f, palette.text, bold = true).apply { text = name })
    words.addView(if (name.isNotEmpty()) label(context, 12f, palette.muted).apply { text = address }
                  else label(context, 14f, palette.text).apply { text = address })
    box.addView(words, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
    return box
}

/** One of a sheet's tiles: a 20dp icon over its 11.5dp label, 64dp high. */
private fun tile(context: Context, palette: Palette, icon: String, name: String, onClick: () -> Unit): View {
    val t = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL; gravity = Gravity.CENTER }
    t.background = android.graphics.drawable.StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_pressed), GradientDrawable().apply { cornerRadius = t.dpf(8); setColor(palette.press) })
    }
    t.isClickable = true
    t.setOnClickListener { onClick() }
    asButton(t, name)
    t.addView(IconView(context, icon, palette.icon), LinearLayout.LayoutParams(t.dp(24), t.dp(24)))
    t.addView(label(context, 11.5f, palette.text).apply { text = name },
        LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = t.dp(4) })
    return t
}

/** A hairline across a sheet, in --line. */
private fun hairline(context: Context, palette: Palette) = View(context).apply {
    setBackgroundColor(palette.line)
    layoutParams = LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1)
}

/**
 * Over a page that has nothing to show, because it failed to load, crashed, was blocked, has
 * a bad certificate or is a dangerous site's: Go's notice (docs/daily-driver.md,
 * docs/blocking.md), its sentence, its second line under it, and its actions as buttons, the
 * primary one first and filled. act runs one by its id; a failed or crashed page's Details is
 * one of Go's actions too, opening its report (docs/crash-and-error-reports.md).
 *
 * A warning's own Details, last, opens in place what is wrong, View certificate, which opens
 * the certificate that failed (viewCertificate, docs/cert-error-page.md), and last Open anyway,
 * the way past. Its room is kept while it is closed, so nothing moves, and what it opens takes
 * no press in its first half second (Wait). One too tall for its place scrolls.
 */
class PageNotice(context: Context, private val act: (String) -> Unit, private val viewCertificate: () -> Unit) : android.widget.ScrollView(context) {
    private val inner = LinearLayout(context)
    private val mark = IconView(context, "warn", 0, 32f)
    private val said = TextView(context)
    private val detail = TextView(context)
    // The primary action on a line of its own, the quiet ones in a row under it that wraps,
    // as the web Mobile shell's notice has them; a warning's stand one under another.
    private val actions = Asking(context)
    private val quiet = WrapRow(context, dp(8))
    private val more = Asking(context)
    // What is drawn, and the tab and address it is of: the shell shows it again at each change
    // of anything, and a button drawn anew under a finger would lose its press.
    private var drawn = ""
    private var of = ""
    private var open = false

    /** Answers that take no press in their first half second, while wait is set. */
    private class Asking(context: Context) : LinearLayout(context) {
        var wait: Wait? = null
        override fun dispatchTouchEvent(e: android.view.MotionEvent) = wait?.touch(e) == true || super.dispatchTouchEvent(e)
        override fun dispatchKeyEvent(e: android.view.KeyEvent) = wait?.key(e) == true || super.dispatchKeyEvent(e)
        override fun onWindowFocusChanged(on: Boolean) {
            super.onWindowFocusChanged(on)
            wait?.windowFocus(on)
        }
    }

    init {
        isFillViewport = true
        isClickable = true
        inner.orientation = LinearLayout.VERTICAL
        inner.gravity = Gravity.CENTER
        inner.setPadding(dp(24), dp(16), dp(24), dp(16))
        addView(inner, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
        inner.addView(mark, LinearLayout.LayoutParams(dp(48), dp(48)))
        said.setTextSize(TypedValue.COMPLEX_UNIT_DIP, 16f)
        said.typeface = semiBold
        said.gravity = Gravity.CENTER
        inner.addView(said, LinearLayout.LayoutParams(WRAP, WRAP).apply { topMargin = dp(12) })
        detail.setTextSize(TypedValue.COMPLEX_UNIT_DIP, 12f)
        detail.gravity = Gravity.CENTER
        inner.addView(detail, LinearLayout.LayoutParams(WRAP, WRAP).apply { topMargin = dp(4) })
        for ((v, top) in listOf(actions to 20, more to 12)) {
            v.orientation = LinearLayout.VERTICAL
            v.gravity = Gravity.CENTER_HORIZONTAL
            inner.addView(v, LinearLayout.LayoutParams(FILL, WRAP).apply { topMargin = dp(top) })
        }
    }

    /**
     * Draws notice, the tab's, as Go sends it: {kind, title, detail, actions, more};
     * certificate: the tab has the one that failed; tab: which tab and address it is of, whose
     * change closes Details.
     */
    fun show(palette: Palette, notice: JSONObject, certificate: Boolean, tab: String) {
        val now = "$tab ${notice.optString("title")}"
        val look = "$now $notice $certificate ${palette.bar} ${palette.text} ${palette.accent} ${palette.accentFill} ${palette.danger}"
        if (look == drawn) return
        drawn = look
        val another = now != of
        if (another) {
            of = now
            open = false
            scrollTo(0, 0)
        }
        setBackgroundColor(palette.bar)
        val kind = notice.optString("kind")
        val crashed = kind == "crashed"
        mark.icon = if (crashed) "reload" else "warn"
        // The warning is in --danger for a bad certificate or a dangerous site.
        mark.color = if (kind == "certificate" || kind == "unsafe") palette.danger else palette.icon
        said.setTextColor(palette.text)
        said.text = notice.optString("title")
        detail.setTextColor(palette.muted)
        detail.text = notice.optString("detail")
        detail.visibility = if (detail.text.isNotEmpty()) VISIBLE else GONE
        actions.removeAllViews()
        quiet.removeAllViews()
        more.removeAllViews()
        val under = notice.optJSONObject("more")
        val list = notice.optJSONArray("actions")
        var past = false
        for (i in 0 until (list?.length() ?: 0)) {
            val a = list!!.getJSONObject(i)
            val primary = a.optBoolean("primary")
            val id = a.optString("id")
            past = past || id == "proceed"
            val b = button(a.optString("title"), if (primary) palette.onAccent else if (under != null) palette.accent else palette.muted, palette) {
                // The way past on the page itself, Continue to site, waits as a question's answers do.
                if (actions.wait?.early() != true) act(id)
            }
            if (primary) {
                b.background = rounded(palette.accentFill, dpf(8))
                actions.addView(b, LinearLayout.LayoutParams(FILL, dp(48)).apply { bottomMargin = dp(8) })
            } else if (under != null) actions.addView(b, LinearLayout.LayoutParams(FILL, dp(48)))
            else quiet.addView(b, ViewGroup.LayoutParams(WRAP, dp(48)))
        }
        if (quiet.childCount > 0) actions.addView(quiet, LinearLayout.LayoutParams(FILL, WRAP))
        if (!past) actions.wait = null
        else if (another || actions.wait == null) actions.wait = Wait(actions) { said }
        more.visibility = if (under == null) GONE else if (open) VISIBLE else INVISIBLE
        if (under != null) details(palette, under, kind == "certificate" && certificate)
    }

    /** A warning's Details button, after its answers, and what it opens. */
    private fun details(palette: Palette, under: JSONObject, certificate: Boolean) {
        val words = TextView(context).apply {
            text = "Details"
            setTextSize(TypedValue.COMPLEX_UNIT_DIP, 14f)
            typeface = medium
        }
        val arrow = IconView(context, "chevron", palette.muted, 14f)
        val b = LinearLayout(context).apply {
            gravity = Gravity.CENTER
            isClickable = true
            isFocusable = true
            addView(words)
            addView(arrow, LinearLayout.LayoutParams(dp(16), dp(16)).apply { marginStart = dp(4) })
        }
        fun turned() {
            words.setTextColor(if (open) palette.text else palette.muted)
            arrow.color = if (open) palette.text else palette.muted
            arrow.rotation = if (open) -90f else 90f
            b.background = if (open) rounded(palette.accentTint, dpf(8)) else pressed(palette)
            more.visibility = if (open) VISIBLE else INVISIBLE
        }
        b.setOnClickListener {
            open = !open
            turned()
            if (open) showOpened(b)
            // Its half second runs from here.
            more.wait = Wait(more) { said }
        }
        b.contentDescription = "Details"
        b.accessibilityDelegate = object : View.AccessibilityDelegate() {
            override fun onInitializeAccessibilityNodeInfo(host: View, info: android.view.accessibility.AccessibilityNodeInfo) {
                super.onInitializeAccessibilityNodeInfo(host, info)
                info.className = "android.widget.Button"
                // A screen reader says Expanded or Collapsed from the one it can do.
                info.addAction(if (open) android.view.accessibility.AccessibilityNodeInfo.AccessibilityAction.ACTION_COLLAPSE else android.view.accessibility.AccessibilityNodeInfo.AccessibilityAction.ACTION_EXPAND)
            }
            override fun performAccessibilityAction(host: View, action: Int, args: android.os.Bundle?): Boolean {
                if (action == android.view.accessibility.AccessibilityNodeInfo.ACTION_EXPAND || action == android.view.accessibility.AccessibilityNodeInfo.ACTION_COLLAPSE) return host.performClick()
                return super.performAccessibilityAction(host, action, args)
            }
        }
        actions.addView(b, LinearLayout.LayoutParams(FILL, dp(48)))
        more.addView(View(context).apply { setBackgroundColor(palette.line) }, LinearLayout.LayoutParams(FILL, 1))
        more.addView(TextView(context).apply {
            text = under.optString("text")
            setTextSize(TypedValue.COMPLEX_UNIT_DIP, 13f)
            setTextColor(palette.muted)
            gravity = Gravity.CENTER
        }, LinearLayout.LayoutParams(WRAP, WRAP).apply { topMargin = dp(12); bottomMargin = dp(4) })
        if (certificate) more.addView(button("View certificate", palette.accent, palette) { if (more.wait?.early() != true) viewCertificate() }, LinearLayout.LayoutParams(FILL, dp(48)))
        val ways = under.optJSONArray("actions")
        for (i in 0 until (ways?.length() ?: 0)) {
            val a = ways!!.getJSONObject(i)
            more.addView(button(a.optString("title"), palette.muted, palette) { if (more.wait?.early() != true) act(a.optString("id")) }, LinearLayout.LayoutParams(FILL, dp(48)))
        }
        turned()
    }

    // What Details opened, brought into view where it lies past the edge: at once, no further
    // than it needs, with Details still in sight (sdk/notice.js).
    private fun showOpened(details: View) {
        val at = android.graphics.Rect(0, 0, details.width, details.height)
        offsetDescendantRectToMyCoords(details, at)
        val past = more.bottom + inner.paddingBottom - scrollY - height
        val room = at.top - dp(8) - scrollY
        scrollBy(0, minOf(past, room).coerceAtLeast(0))
    }

    // Medium, primary and quiet alike, as the web Mobile shell's .text-button.
    private fun button(title: String, color: Int, palette: Palette, press: () -> Unit) = TextView(context).apply {
        text = title
        setTextSize(TypedValue.COMPLEX_UNIT_DIP, 14f)
        typeface = medium
        gravity = Gravity.CENTER
        setPadding(dp(12), 0, dp(12), 0)
        isClickable = true
        setTextColor(color)
        background = pressed(palette)
        setOnClickListener { press() }
        asButton(this, title)
    }

    private fun pressed(palette: Palette) = android.graphics.drawable.StateListDrawable().apply {
        addState(intArrayOf(android.R.attr.state_pressed), rounded(palette.press, dpf(8)))
    }

    override fun onMeasure(widthSpec: Int, heightSpec: Int) {
        // The actions no wider than a phone's, on a tablet too.
        val most = dp(360)
        val width = if (MeasureSpec.getSize(widthSpec) - inner.paddingLeft - inner.paddingRight > most) most else FILL
        for (v in listOf(actions, more)) (v.layoutParams as LinearLayout.LayoutParams).width = width
        super.onMeasure(widthSpec, heightSpec)
    }

    private companion object {
        const val WRAP = ViewGroup.LayoutParams.WRAP_CONTENT
        const val FILL = ViewGroup.LayoutParams.MATCH_PARENT
    }
}

/** Its children in rows, each row centred, starting a new row when the next doesn't fit. */
class WrapRow(context: Context, private val gap: Int) : ViewGroup(context) {
    override fun onMeasure(widthSpec: Int, heightSpec: Int) {
        val width = MeasureSpec.getSize(widthSpec)
        var x = 0
        var y = 0
        var rowHeight = 0
        for (i in 0 until childCount) {
            val c = getChildAt(i)
            if (c.visibility == GONE) continue
            measureChild(c, MeasureSpec.makeMeasureSpec(width, MeasureSpec.AT_MOST), heightSpec)
            if (x > 0 && x + gap + c.measuredWidth > width) {
                y += rowHeight + gap
                x = 0
                rowHeight = 0
            }
            x += (if (x > 0) gap else 0) + c.measuredWidth
            rowHeight = maxOf(rowHeight, c.measuredHeight)
        }
        setMeasuredDimension(width, y + rowHeight)
    }

    override fun onLayout(changed: Boolean, l: Int, t: Int, r: Int, b: Int) {
        val width = r - l
        val row = mutableListOf<View>()
        var y = 0
        fun place() {
            val used = row.sumOf { it.measuredWidth } + gap * (row.size - 1)
            var x = (width - used) / 2
            for (c in row) {
                c.layout(x, y, x + c.measuredWidth, y + c.measuredHeight)
                x += c.measuredWidth + gap
            }
            y += (row.maxOfOrNull { it.measuredHeight } ?: 0) + gap
            row.clear()
        }
        var x = 0
        for (i in 0 until childCount) {
            val c = getChildAt(i)
            if (c.visibility == GONE) continue
            if (row.isNotEmpty() && x + gap + c.measuredWidth > width) {
                place()
                x = 0
            }
            x += (if (row.isNotEmpty()) gap else 0) + c.measuredWidth
            row.add(c)
        }
        if (row.isNotEmpty()) place()
    }
}

/** The web's weight 600, for the sheet's title and the folder chosen. */
private val semiBold: android.graphics.Typeface = android.graphics.Typeface.create(android.graphics.Typeface.DEFAULT, 600, false)
private val medium: android.graphics.Typeface = android.graphics.Typeface.create(android.graphics.Typeface.DEFAULT, 500, false)

/** A folder a bookmark can go in, as the web shells' folders() gives it: its id, '' for the top. */
data class Folder(val id: String, val title: String, val depth: Int)

/**
 * Every folder as a place a bookmark can go, from Go's flat list of bookmarks and folders:
 * the top first, Bookmarks, then each folder under the one it is in, in their places.
 */
fun folders(list: List<JSONObject>): List<Folder> {
    val under = list.filter { it.optString("kind") == "folder" }.groupBy { it.optString("parent") }
    val out = mutableListOf(Folder("", "Bookmarks", 0))
    fun walk(parent: String, depth: Int) {
        for (f in under[parent].orEmpty()) {
            out.add(Folder(f.getString("id"), f.optString("title"), depth))
            walk(f.getString("id"), depth + 1)
        }
    }
    walk("", 1)
    return out
}

/**
 * The folders something can go into, one chosen, between two rules: the star's panel's and a
 * held folder's Move to…, as the web Mobile shell's FolderPicker. Each is its whole 48dp row.
 */
private fun folderPicker(c: LinearLayout, palette: Palette, places: List<Folder>, chosen: () -> String, choose: (String) -> Unit) {
    val context = c.context
    val rows = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    val views = mutableListOf<Pair<Folder, LinearLayout>>()
    fun mark() {
        for ((f, row) in views) {
            val on = f.id == chosen()
            row.isSelected = on
            row.background = android.graphics.drawable.StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_pressed), android.graphics.drawable.ColorDrawable(palette.press))
                addState(intArrayOf(), android.graphics.drawable.ColorDrawable(if (on) palette.accentSoft else android.graphics.Color.TRANSPARENT))
            }
            (row.getChildAt(1) as TextView).typeface = if (on) semiBold else android.graphics.Typeface.DEFAULT
            // The chosen one's tick at its end: its tint is faint in dark, and a colour alone.
            row.getChildAt(2).visibility = if (on) View.VISIBLE else View.INVISIBLE
        }
    }
    for (f in places) {
        val row = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            minimumHeight = dp(48)
            setPadding(dp(20 + f.depth * 20), 0, dp(20), 0)
            isClickable = true
        }
        // The web row's numbers: the 20dp icon at 20 + depth × 20 from the left, then 12 to the title.
        row.addView(IconView(context, "folder", palette.icon), LinearLayout.LayoutParams(row.dp(20), row.dp(24)).apply { marginEnd = row.dp(12) })
        row.addView(label(context, 15f, palette.text).apply { text = f.title },
            LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
        row.addView(label(context, 14f, palette.accent).apply { text = "✓" })
        row.contentDescription = f.title
        // A choice of one, to a screen reader and the driver, checked while it is the folder.
        row.accessibilityDelegate = object : View.AccessibilityDelegate() {
            override fun onInitializeAccessibilityNodeInfo(host: View, info: android.view.accessibility.AccessibilityNodeInfo) {
                super.onInitializeAccessibilityNodeInfo(host, info)
                info.className = "android.widget.RadioButton"
                info.isCheckable = true
                info.isChecked = f.id == chosen()
            }
        }
        row.setOnClickListener { choose(f.id); mark() }
        views.add(f to row)
        rows.addView(row)
    }
    mark()
    val scroll = object : android.widget.ScrollView(context) {
        // At most 40% of the screen, as the web sheet's 40vh, scrolling past that.
        override fun onMeasure(w: Int, h: Int) {
            val most = (resources.displayMetrics.heightPixels * 0.4f).toInt()
            super.onMeasure(w, MeasureSpec.makeMeasureSpec(most, MeasureSpec.AT_MOST))
        }
    }
    // Its own rows first, then the sheet's.
    scroll.isNestedScrollingEnabled = true
    scroll.addView(rows)
    c.addView(View(context).apply { setBackgroundColor(palette.line) }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1))
    c.addView(scroll)
    c.addView(View(context).apply { setBackgroundColor(palette.line) }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, 1))
}

/**
 * The folders entry id can go into, as folders gives them: for a folder, not itself nor one
 * it holds, which Go refuses too.
 */
fun foldersFor(list: List<JSONObject>, id: String): List<Folder> {
    val out = mutableListOf<Folder>()
    var inside = 0
    for (f in folders(list)) {
        if (inside > 0 && f.depth > inside) continue
        inside = if (f.id == id) f.depth else 0
        if (inside == 0) out.add(f)
    }
    return out
}

/**
 * A held folder's Move to… (docs/shells.md, What a hold gives), the web Mobile shell's
 * MoveSheet: the folders it can go into, the one it is in chosen. Move gives the one chosen;
 * Cancel, the back key, a tap outside or a swipe down leaves it where it is.
 */
fun moveSheet(s: Sheet, palette: Palette, entry: JSONObject, list: List<JSONObject>, move: (String) -> Unit, cancel: () -> Unit) {
    val context = s.context
    val c = s.content
    var parent = entry.optString("parent")
    c.addView(label(context, 16f, palette.text).apply {
        text = "Move “${entry.optString("title")}” to"
        typeface = semiBold
        setSingleLine(true)
        ellipsize = android.text.TextUtils.TruncateAt.END
        setPadding(dp(20), dp(4), dp(20), dp(12))
    })
    val buttons = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.END }
    buttons.setPadding(buttons.dp(20), buttons.dp(12), buttons.dp(20), buttons.dp(4))
    sheetButton(buttons, palette, "Cancel", false, cancel)
    val go = sheetButton(buttons, palette, "Move", true) { move(parent) }
    // Move waits for a folder other than the one it is in: dimmed, and a press does nothing.
    fun ready() {
        val changed = parent != entry.optString("parent")
        go.isEnabled = changed
        go.isClickable = changed
        go.alpha = if (changed) 1f else 0.5f
    }
    folderPicker(c, palette, foldersFor(list, entry.optString("id")), { parent }) { parent = it; ready() }
    ready()
    c.addView(buttons)
}

// One of a sheet's buttons at its foot: the quiet one, or the primary, filled with the accent.
private fun sheetButton(buttons: LinearLayout, palette: Palette, text: String, primary: Boolean, run: () -> Unit): View {
    val b = label(buttons.context, 15f, if (primary) palette.onAccent else palette.muted, bold = primary).apply {
        this.text = text
        gravity = Gravity.CENTER
        minWidth = dp(48)
        setPadding(dp(18), 0, dp(18), 0)
        isClickable = true
        setOnClickListener { run() }
        background = android.graphics.drawable.StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_pressed), rounded(if (primary) Palette.alpha(palette.accentFill, 0.85f) else palette.press, dpf(10)))
            addState(intArrayOf(), rounded(if (primary) palette.accentFill else android.graphics.Color.TRANSPARENT, dpf(10)))
        }
    }
    asButton(b, text)
    buttons.addView(b, LinearLayout.LayoutParams(LinearLayout.LayoutParams.WRAP_CONTENT, buttons.dp(48)).apply { marginStart = buttons.dp(8) })
    return b
}

/**
 * The star's panel as a sheet (docs/bookmark-folders.md), the web Mobile shell's BookmarkSheet:
 * what the menu's Bookmark shows once Go has bookmarked the page into the folder last saved in.
 * Its name and its folder can change: Done, or Enter in the name, saves them, and the next
 * bookmark goes into that folder too. The back key, a tap outside or a swipe down closes it
 * with the bookmark kept as it was; Remove takes it away.
 */
fun bookmarkSheet(s: Sheet, palette: Palette, bookmark: JSONObject, added: Boolean, list: List<JSONObject>,
                  save: (String, String) -> Unit, remove: () -> Unit) {
    val context = s.context
    val c = s.content
    var parent = bookmark.optString("parent")
    val said = if (added) "Bookmarked" else "Edit bookmark"
    c.addView(label(context, 16f, palette.text).apply {
        text = said
        typeface = semiBold
        setPadding(dp(20), dp(4), dp(20), dp(12))
    })
    c.addView(label(context, 13f, palette.muted).apply {
        text = "Name"
        setPadding(dp(20), 0, dp(20), dp(6))
    })
    val name = EditText(context).apply {
        setText(bookmark.optString("title"))
        contentDescription = "Name"
        setSingleLine(true)
        setTextSize(TypedValue.COMPLEX_UNIT_DIP, 15f)
        setTextColor(palette.text)
        inAccent(palette)
        inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_FLAG_CAP_SENTENCES
        imeOptions = EditorInfo.IME_ACTION_DONE
        background = rounded(palette.surface, dpf(10), palette.line, dp(1))
        setPadding(dp(12), 0, dp(12), 0)
    }
    fun done() = save(name.text.toString().trim(), parent)
    // Done on the keyboard, or Enter on one plugged in.
    onEnter(name) { done() }
    c.addView(name, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, name.dp(48)).apply {
        marginStart = name.dp(20); marginEnd = name.dp(20); bottomMargin = name.dp(12)
    })

    // The folders, the bookmark's own chosen, once there is a folder.
    val places = folders(list)
    if (places.size > 1) {
        c.addView(label(context, 13f, palette.muted).apply {
            text = "Folder"
            setPadding(dp(20), dp(4), dp(20), dp(6))
        })
        folderPicker(c, palette, places, { parent }) { parent = it }
    }

    val buttons = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.END }
    buttons.setPadding(buttons.dp(20), buttons.dp(12), buttons.dp(20), buttons.dp(4))
    sheetButton(buttons, palette, "Remove", false, remove)
    sheetButton(buttons, palette, "Done", true) { done() }
    c.addView(buttons)
}

/**
 * A site's question, as the Mobile shell's PermissionSheet has it: a glyph and the question,
 * its first bold characters in bold, with a muted line under it when there is more to say,
 * then the answers, (label, choice), as full-width 48dp rows, the last the primary, nearest
 * the thumb. Closing the sheet any other way is no answer. So does a download of a file the
 * list has already ask (docs/daily-driver.md, "Downloaded already").
 */
fun questionSheet(s: Sheet, palette: Palette, question: String, bold: Int, choices: List<Pair<String, String>>, icon: String, line: String, answer: (String) -> Unit) {
    val context = s.context
    val wait = Wait(s) { s.title ?: s }
    s.wait = wait
    val head = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL }
    head.setPadding(head.dp(20), head.dp(4), head.dp(20), head.dp(8))
    head.addView(IconView(context, icon, palette.icon), LinearLayout.LayoutParams(head.dp(24), head.dp(24)).apply { marginEnd = head.dp(12) })
    val words = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    words.addView(label(context, 15f, palette.text).apply {
        // The whole question, over as many lines as it takes: a long file name is most of it,
        // and one line cut "is already downloaded" short.
        s.title = this
        setSingleLine(false)
        maxLines = 4
        text = android.text.SpannableString(question).apply {
            setSpan(android.text.style.StyleSpan(android.graphics.Typeface.BOLD), 0, bold, android.text.Spanned.SPAN_EXCLUSIVE_EXCLUSIVE)
        }
    })
    if (line.isNotEmpty()) {
        words.addView(label(context, 13f, palette.muted).apply {
            setSingleLine(false)
            maxLines = 6
            text = line
        }, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, LinearLayout.LayoutParams.WRAP_CONTENT).apply { topMargin = head.dp(4) })
    }
    head.addView(words, LinearLayout.LayoutParams(0, LinearLayout.LayoutParams.WRAP_CONTENT, 1f))
    s.content.addView(head)
    val buttons = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    buttons.setPadding(buttons.dp(20), buttons.dp(8), buttons.dp(20), buttons.dp(4))
    fun button(text: String, choice: String, primary: Boolean) {
        val b = label(context, 15f, if (primary) palette.onAccent else palette.text, bold = primary).apply {
            this.text = text
            gravity = Gravity.CENTER
            isClickable = true
            setOnClickListener { if (!wait.early()) answer(choice) }
            background = android.graphics.drawable.StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_pressed), rounded(if (primary) Palette.alpha(palette.accentFill, 0.85f) else palette.press, dpf(10)))
                addState(intArrayOf(), rounded(if (primary) palette.accentFill else android.graphics.Color.TRANSPARENT, dpf(10)))
            }
        }
        asButton(b, text)
        buttons.addView(b, LinearLayout.LayoutParams(LinearLayout.LayoutParams.MATCH_PARENT, buttons.dp(48)).apply { topMargin = buttons.dp(8) })
    }
    choices.forEachIndexed { i, (label, choice) -> button(label, choice, i == choices.lastIndex) }
    s.content.addView(buttons)
}
