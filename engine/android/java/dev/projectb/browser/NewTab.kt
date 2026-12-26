package dev.projectb.browser

import android.annotation.SuppressLint
import android.content.Context
import android.view.Gravity
import android.view.View
import android.widget.FrameLayout
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import org.json.JSONArray
import org.json.JSONObject

/**
 * Over a new tab, which has no page yet, as the web Mobile shell's NewTab.svelte
 * (docs/daily-driver.md, A new tab): the sites visited most, named by their site; then
 * Recently closed folded to one row with its count, which opens in place, each address in it
 * once, a tap reopening one in this tab's place; then the top bookmark folder, a folder
 * opening in place in the section, its path in the heading, All at its end opening the
 * bookmark pages. The density (docs/design-system.md, On a phone) sets how much it fits:
 * Compact's 30dp squares five to a row, one row of sites and two of bookmarks; Tiles' 56dp
 * squares four to a row; List's one-line rows. A section's ⋯ chooses the density. A hold on a
 * site or a closed tab gives the link sheet with its Remove.
 */
@SuppressLint("ViewConstructor")
class NewTab(context: Context, private val on: Actions) : ScrollView(context) {
    interface Actions {
        fun send(m: JSONObject)
        /** A closed tab's row, reopened in this tab's place. */
        fun reopen(row: JSONObject)
        fun holdLink(url: String, title: String, extra: List<HeldRow>)
        /** A held folder's own rows: Rename, Move to… and Delete. */
        fun holdFolder(folder: JSONObject)
        fun density()
        /** The Background panel (docs/wallpapers.md). */
        fun background()
        /** The page has another size, or has come into view or gone. */
        fun sized()
        fun seen(now: Boolean)
    }

    /** Whether a scene is behind the page: what it holds sits at the foot on a card then. */
    var scene = false
    /** Whether the Background panel is open: the card steps aside, so the scene shows whole. */
    var choosing = false
        set(v) { field = v; card?.visibility = if (v) INVISIBLE else VISIBLE }
    private var card: View? = null

    /** Where what holds words is, in this view: what moves over the scene keeps clear of it. */
    fun cardAt(): android.graphics.Rect? = card?.takeIf { it.visibility == VISIBLE && it.width > 0 }?.let { c ->
        android.graphics.Rect(0, 0, c.width, c.height).also { offsetDescendantRectToMyCoords(c, it) }
    }

    override fun onSizeChanged(w: Int, h: Int, oldw: Int, oldh: Int) {
        super.onSizeChanged(w, h, oldw, oldh)
        on.sized()
    }

    override fun onVisibilityAggregated(isVisible: Boolean) {
        super.onVisibilityAggregated(isVisible)
        on.seen(isVisible)
    }

    private val column = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    private var sites = JSONArray()
    private var closed = JSONArray()
    private var closedOpen = false
    // The folder the Bookmarks section shows: '' the top.
    private var here = ""
    // The ids of the asks for the sites and the closed tabs, so their answers come here.
    var sitesAsk = 0
        private set
    var closedAsk = 0
        private set
    private var drawn: (() -> Unit)? = null
    // What the page was last drawn from: it is drawn again only when that changes, as Go's
    // messages redraw the shell often, and a tree made anew each time never lets Android's
    // accessibility settle (uiautomator, a screen reader).
    private var drawnFrom: List<Any> = emptyList()

    init {
        isClickable = true
        contentDescription = "New tab"
        overScrollMode = OVER_SCROLL_NEVER
        isVerticalScrollBarEnabled = false
        column.setPadding(dp(16), dp(16), dp(16), dp(24))
        addView(column)
    }

    /** Asks Go again for the sites and the closed tabs, by ids of the page's own. */
    fun ask() {
        sitesAsk = ++asks
        on.send(JSONObject().put("t", "suggest").put("id", sitesAsk).put("text", "").put("kinds", JSONArray().put("history")))
        closedAsk = ++asks
        on.send(JSONObject().put("t", "suggest").put("id", closedAsk).put("text", "").put("kinds", JSONArray().put("closed")))
    }

    /** Go's answer to one of its asks; false when it is not this page's. */
    fun answer(id: Int, items: JSONArray): Boolean {
        when (id) {
            sitesAsk -> sites = items
            closedAsk -> closed = items
            else -> return false
        }
        drawn?.invoke()
        return true
    }

    /** A new tab starts at the top folder, Recently closed folded. */
    fun reset() {
        here = ""
        closedOpen = false
        drawnFrom = emptyList()
    }

    /** download: what Downloads' row says after its name, empty for no row. */
    fun show(palette: Palette, density: String, bookmarks: List<JSONObject>, showBookmarks: Boolean, download: String) {
        this.download = download
        val from = listOf(scene, palette.bar, palette.surface, palette.text, density, bookmarks, showBookmarks, download)
        if (from == drawnFrom) return
        drawnFrom = from
        draw(palette, density, bookmarks, showBookmarks)
    }

    // What Downloads' row says after its name, and its label, so a running download's percent
    // changes that alone: drawing the page again at each step kept Android's tree from
    // settling, as the shell's did (MobileNativeShell, "downloads").
    private var download = ""
    private var downloadEnd: TextView? = null
    private var downloadPercent: TextView? = null

    // A running download's note ends in its percent, or Waiting, which shows whole after the
    // name, cut first.
    private fun noteParts(note: String): Pair<String, String> {
        val m = Regex("^(.*)( · (?:\\d+%|Waiting))$").find(note) ?: return note to ""
        return m.groupValues[1] to m.groupValues[2]
    }

    /** The downloads have changed: the row's words, or the row itself as it comes or goes. */
    fun download(note: String) {
        if (note == download) return
        val row = downloadEnd
        val was = download
        download = note
        drawnFrom = drawnFrom.dropLast(1) + note
        if (row != null && was.isNotEmpty() && note.isNotEmpty()) {
            val (file, percent) = noteParts(note)
            row.text = file
            downloadPercent?.apply { text = percent; visibility = if (percent.isEmpty()) GONE else VISIBLE }
            (row.parent as View).contentDescription = "Downloads, $note"
        } else drawn?.invoke()
    }

    private fun draw(given: Palette, density: String, bookmarks: List<JSONObject>, showBookmarks: Boolean) {
        drawn = { draw(given, density, bookmarks, showBookmarks) }
        val palette = if (scene) given.onScene() else given
        downloadEnd = null
        downloadPercent = null
        if (!scene) setBackgroundColor(palette.bar)
        column.removeAllViews()
        isFillViewport = scene
        column.gravity = if (scene) Gravity.BOTTOM else Gravity.TOP
        val into = if (!scene) column else LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(12), dp(16), dp(12), dp(4))
            background = rounded(palette["--scene-card"], dpf(16))
            visibility = if (choosing) INVISIBLE else VISIBLE
        }
        card = if (scene) into else null
        val few = if (density == "tiles") 4 else 5
        val perRow = if (density == "tiles") 4 else 5

        // Frequently visited, by each site's name.
        val siteRows = (0 until sites.length()).map { sites.getJSONObject(it) }.take(few)
        if (siteRows.isNotEmpty()) {
            into.addView(heading(palette, "Frequently visited", dots = true))
            val names = siteNames(siteRows.map { hostOf(it.optString("url")).ifEmpty { it.optString("detail") } })
            val items = siteRows.mapIndexed { i, row ->
                Item(names[i], row.optString("url"), folder = null, onClick = {
                    on.send(JSONObject().put("t", "chooseSuggestion").put("row", row).put("newTab", false))
                }, onHold = {
                    on.holdLink(row.optString("url"), names[i], listOf(HeldRow("close", "Remove", danger = true) {
                        on.send(JSONObject().put("t", "forgetSite").put("url", row.optString("url")))
                        ask()
                    }))
                })
            }
            into.addView(section(palette, density, perRow, items, "Frequently visited"))
        }

        // Recently closed, folded to one row; each address once, the latest first.
        val seen = HashSet<String>()
        val closedRows = (0 until closed.length()).map { closed.getJSONObject(it) }.filter { seen.add(it.optString("url")) }
        if (closedRows.isNotEmpty()) {
            val box = surfaceBox(palette)
            val fold = line(palette, null, "Recently closed", closedRows.size.toString(), chevron = true, open = closedOpen) {
                closedOpen = !closedOpen
                drawn?.invoke()
            }
            fold.contentDescription = "Recently closed, ${closedRows.size}"
            box.addView(fold)
            if (closedOpen) {
                for (row in closedRows) {
                    val url = row.optString("url")
                    val title = row.optString("title").takeIf { it.isNotEmpty() && it != url } ?: url.replace(Regex("^https?://"), "")
                    box.addView(hairline(palette))
                    val r = line(palette, JSONObject().put("url", url), title, hostOf(url)) { on.reopen(row) }
                    r.setOnLongClickListener {
                        on.holdLink(url, title, listOf(HeldRow("close", "Remove from list", danger = true) {
                            on.send(JSONObject().put("t", "forgetClosed").put("url", url))
                            ask()
                        }))
                        true
                    }
                    box.addView(r)
                }
            }
            into.addView(box, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(20) })
        }

        // Downloads, one row of the same kind, while the list has anything: the latest file, or
        // a running one with how far it has got; a tap opens the Downloads page.
        if (download.isNotEmpty()) {
            val box = surfaceBox(palette)
            val (file, percent) = noteParts(download)
            val row = line(palette, null, "Downloads", file, chevron = true) {
                on.send(JSONObject().put("t", "run").put("text", "downloads.show"))
            }
            row.contentDescription = "Downloads, $download"
            // Its words, the last label, before the chevron; a running one's percent after them.
            // The words take the width "Downloads" leaves, to its right, as the web row's note
            // does, so a long name is cut only where the row ends, not at a line's 170dp.
            val labels = (0 until row.childCount).map { row.getChildAt(it) }.filterIsInstance<TextView>()
            val end = labels.last()
            labels.first().layoutParams = LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT)
            end.maxWidth = Int.MAX_VALUE
            end.gravity = Gravity.END
            end.layoutParams = LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply { marginStart = dp(8) }
            downloadEnd = end
            downloadPercent = label(context, 13f, palette.muted).apply {
                text = percent
                visibility = if (percent.isEmpty()) GONE else VISIBLE
            }.also { row.addView(it, row.indexOfChild(end) + 1, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT)) }
            box.addView(row)
            into.addView(box, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(20) })
        }

        // Bookmarks: the folder in place, its path in the heading, All at its end.
        if (showBookmarks) {
            if (here.isNotEmpty() && bookmarks.none { it.optString("id") == here }) here = ""
            val entries = bookmarks.filter { it.optString("parent") == here }
                .sortedBy { if (it.optString("kind") == "folder") 0 else 1 }
            if (entries.isNotEmpty() || here.isNotEmpty()) {
                into.addView(trail(palette, bookmarks))
                val items = entries.take(10).map { e ->
                    val folder = e.optString("kind") == "folder"
                    Item(e.optString("title").ifEmpty { e.optString("url") }, e.optString("url"),
                        folder = if (folder) bookmarks.count { it.optString("parent") == e.optString("id") && it.optString("kind") == "bookmark" } else null,
                        onClick = {
                            if (folder) { here = e.optString("id"); drawn?.invoke() }
                            else on.send(JSONObject().put("t", "navigate").put("text", e.optString("url")))
                        }, onHold = { if (folder) on.holdFolder(e) else on.holdLink(e.optString("url"), e.optString("title"), emptyList()) })
                }
                if (items.isEmpty()) into.addView(label(context, 13f, palette.muted).apply { text = "This folder is empty."; setPadding(dp(4), dp(8), 0, 0) })
                else into.addView(section(palette, density, perRow, items, "Bookmarks"))
            }
        }

        // The Background panel's way in, at the end.
        val way = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER
            isClickable = true
            setOnClickListener { on.background() }
        }
        way.addView(IconView(context, "image", palette.icon, 18f), LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(6) })
        way.addView(label(context, 13f, palette.muted).apply { text = "Background" })
        asButton(way, "Background")
        into.addView(way, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48)))
        if (scene) column.addView(into, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
    }

    // A tile's or a row's: its name, its address, or a folder's count, and what a tap and a hold do.
    private class Item(val name: String, val url: String, val folder: Int?, val onClick: () -> Unit, val onHold: (() -> Unit)?)

    private fun section(palette: Palette, density: String, perRow: Int, items: List<Item>, name: String): View {
        if (density == "list") {
            val box = surfaceBox(palette)
            box.contentDescription = name
            for ((i, item) in items.withIndex()) {
                if (i > 0) box.addView(hairline(palette))
                val r = if (item.folder != null) line(palette, null, item.name, item.folder.toString(), chevron = true, folder = true, onClick = item.onClick)
                else line(palette, JSONObject().put("url", item.url).put("title", item.name), item.name, if (name == "Bookmarks") hostOf(item.url) else "", onClick = item.onClick)
                item.onHold?.let { h -> r.setOnLongClickListener { h(); true } }
                box.addView(r)
            }
            return box.also { it.layoutParams = LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(20) } }
        }
        val square = if (density == "tiles") 56f else 30f
        val grid = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
        for (start in items.indices step perRow) {
            val row = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL }
            for (k in 0 until perRow) {
                val item = items.getOrNull(start + k)
                // A gap has no height of its own: a plain View that wraps takes all the room there is.
                if (item == null) row.addView(View(context), LinearLayout.LayoutParams(0, 0, 1f))
                else row.addView(tile(palette, item, square), LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
            }
            grid.addView(row, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { if (start > 0) topMargin = dp(12) })
        }
        grid.layoutParams = LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { bottomMargin = dp(20) }
        return grid
    }

    // A square over a one-line name with an ellipsis: a site's letter, or a folder's mark.
    private fun tile(palette: Palette, item: Item, square: Float): View {
        val t = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            gravity = Gravity.CENTER_HORIZONTAL
            isClickable = true
            setOnClickListener { item.onClick() }
            item.onHold?.let { h -> setOnLongClickListener { h(); true } }
            minimumHeight = dp(48)
        }
        t.addView(mark(palette, item, square), LinearLayout.LayoutParams(dp(square.toInt()), dp(square.toInt())))
        t.addView(label(context, 12f, palette.text).apply { text = item.name; gravity = Gravity.CENTER; setPadding(dp(2), 0, dp(2), 0) },
            LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { topMargin = dp(4) })
        asButton(t, item.name)
        return t
    }

    private fun mark(palette: Palette, item: Item, square: Float): View =
        if (item.folder != null) FrameLayout(context).apply {
            background = rounded(palette.accentTint, dpf(square * 0.28f), palette.line, dp(1))
            addView(IconView(context, "folder", palette.icon, if (square > 40) 24f else 18f), FrameLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        } else FaviconView(context, palette, square, onBar = true).apply { set(JSONObject().put("url", item.url).put("title", item.name)) }

    // A one-line row of 48dp: a mark, the name, then the end words in --muted, and a chevron,
    // which points down on a row whose own rows are open under it.
    private fun line(palette: Palette, site: JSONObject?, name: String, end: String, chevron: Boolean = false,
                     folder: Boolean = false, open: Boolean = false, onClick: () -> Unit): LinearLayout {
        val r = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(12), 0, dp(12), 0)
            isClickable = true
            setOnClickListener { onClick() }
            background = android.graphics.drawable.StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_pressed), android.graphics.drawable.ColorDrawable(palette.press))
            }
            minimumHeight = dp(48)
        }
        if (folder) r.addView(IconView(context, "folder", palette.icon, 18f), LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(10) })
        else if (site != null) r.addView(FaviconView(context, palette, 24f).apply { set(site) }, LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(10) })
        r.addView(label(context, 13f, palette.text).apply { text = name }, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        if (end.isNotEmpty()) r.addView(label(context, 13f, palette.muted).apply { text = end; maxWidth = dp(170) },
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply { marginStart = dp(8) })
        if (chevron) r.addView(IconView(context, "chevron", palette.muted, 16f).apply { if (open) rotation = 90f }, LinearLayout.LayoutParams(dp(20), dp(20)).apply { marginStart = dp(4) })
        asButton(r, name)
        r.layoutParams = LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48))
        return r
    }

    // A section's heading, with its ⋯, which chooses the density.
    private fun heading(palette: Palette, title: String, dots: Boolean): View {
        val h = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL }
        h.addView(label(context, 13f, palette.muted).apply { text = title; setPadding(dp(4), 0, 0, 0) }, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        if (dots) h.addView(IconButton(context, "dots", "Density").apply {
            ink = palette.icon; press = palette.press; iconSize = 18f
            setOnClickListener { on.density() }
        }, LinearLayout.LayoutParams(dp(48), dp(48)))
        return h
    }

    // The Bookmarks heading: the folders down to the one shown, each above it a tap back to it,
    // in --muted as All is, and so is Bookmarks alone, a heading like the others; All opens
    // the bookmark pages.
    private fun trail(palette: Palette, bookmarks: List<JSONObject>): View {
        val h = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL }
        val path = ArrayList<Pair<String, String>>()
        var at = here
        while (at.isNotEmpty()) {
            val f = bookmarks.firstOrNull { it.optString("id") == at } ?: break
            path.add(0, at to f.optString("title"))
            at = f.optString("parent")
        }
        path.add(0, "" to "Bookmarks")
        val crumbs = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL; setPadding(dp(4), 0, 0, 0) }
        for ((i, f) in path.withIndex()) {
            if (i > 0) crumbs.addView(label(context, 13f, palette.muted).apply { text = " › " })
            val last = i == path.size - 1
            val c: TextView = label(context, 13f, if (last && i > 0) palette.text else palette.muted).apply { text = f.second }
            if (!last) {
                c.isClickable = true
                c.minHeight = dp(48)
                c.gravity = Gravity.CENTER_VERTICAL
                c.setOnClickListener { here = f.first; drawn?.invoke() }
                asButton(c, f.second)
            }
            crumbs.addView(c, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply { if (last) weight = 0f })
        }
        h.addView(crumbs, LinearLayout.LayoutParams(0, dp(48), 1f))
        val all = label(context, 13f, palette.muted).apply {
            text = "All"
            gravity = Gravity.CENTER
            minWidth = dp(48)
            isClickable = true
            setOnClickListener { on.send(JSONObject().put("t", "run").put("text", "bookmarks.show")) }
        }
        asButton(all, "All bookmarks")
        h.addView(all, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, dp(48)))
        return h
    }

    private fun surfaceBox(palette: Palette) = LinearLayout(context).apply {
        orientation = LinearLayout.VERTICAL
        background = rounded(palette.surface, dpf(16))
        clipToOutline = true
    }

    private fun hairline(palette: Palette) = View(context).apply {
        setBackgroundColor(palette.line)
        layoutParams = LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 1)
    }

    companion object {
        // The asks' ids: far from the address field's, which count up from 0.
        private var asks = 1 shl 20

        /**
         * Each site's name under its tile: its host without its last part, bank for
         * bank.example; where two would read alike, as example.com and example.org, both keep it.
         */
        fun siteNames(hosts: List<String>): List<String> {
            val short = hosts.map { h -> if (h.contains('.')) h.substring(0, h.lastIndexOf('.')) else h }
            return hosts.indices.map { i -> if (short.count { it == short[i] } > 1) hosts[i] else short[i] }
        }
    }
}
