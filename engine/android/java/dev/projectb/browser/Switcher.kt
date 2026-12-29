package dev.projectb.browser

import android.annotation.SuppressLint
import android.content.Context
import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.drawable.GradientDrawable
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.ViewGroup
import android.view.accessibility.AccessibilityNodeInfo
import android.widget.FrameLayout
import android.widget.HorizontalScrollView
import android.widget.LinearLayout
import android.widget.ScrollView
import org.json.JSONObject
import kotlin.math.abs

/**
 * The tab switcher, over the page, as the web Mobile shell's Switcher.svelte: the workspaces as
 * chips while there are two or more, which choose the cards shown; then two columns
 * of cards, the active one ringed. A tab's card: a tap shows it, its × or a swipe sideways closes
 * it; held still for a moment it lifts: let go where it is, it opens its menu; moved, it follows
 * the finger, and let go over another card it joins that card's group or starts one with it. A
 * group is one card where its first tab is, with its colour along the top and its tabs'
 * favicons as pictures; a tap on it opens the group's sheet, where each tab is a row. It
 * lifts and swipes as a tab's card does: let go where it is, its menu; dragged onto another
 * card, the group moves before it; swiped away, it closes, asking first for more than one tab.
 * A held workspace chip gives its menu.
 *
 * As Go's switcherView says (docs/design-system.md, On a phone), the tabs are those cards, or a
 * list: one 48dp row a tab, its favicon, title, host and ×, the active one marked on its edge,
 * and a group one row, its colour, name and count, that opens its sheet; rows lift, swipe and
 * drop as cards do. The grid and list buttons at the top change it alone (view).
 */
@SuppressLint("ViewConstructor")
class Switcher(context: Context, private val on: Actions) : FrameLayout(context) {
    interface Actions {
        fun pick(id: Long)
        fun closeTab(id: Long)
        fun card(id: Long)
        /** A tab's sound mark: muted, or unmuted, whichever it isn't. */
        fun mute(tab: JSONObject)
        fun group(id: String)
        fun closeGroup(id: String)
        fun workspace(id: String)
        fun holdGroup(id: String)
        fun holdWorkspace(id: String)
        /** A tab's card let go on a tab's card, or on a group's (group set, onto 0). */
        fun dropTab(id: Long, onto: Long, group: String?)
        /** A group's card let go on a card: before that card's first tab. */
        fun moveGroup(group: String, before: Long)
        /** The grid or list button: "grid" or "list". */
        fun view(v: String)
    }

    // What each card stands for, for where a lifted card is let go.
    private class Target(val tab: Long, val group: String?)
    private val targets = ArrayList<Pair<View, Target>>()
    // Takes a lifted card's picture out of the window's overlay, for show() as it remakes the
    // cards under a finger: the card it was is gone, and the picture would stay on screen.
    private var unlift: (() -> Unit)? = null

    private val head = LinearLayout(context)
    private val chips = LinearLayout(context)
    private val chipScroll = HorizontalScrollView(context)
    private val asGrid = IconButton(context, "grid", "Grid")
    private val asList = IconButton(context, "list", "List")
    private val grid = LinearLayout(context)
    private val scroll = ScrollView(context)

    init {
        isClickable = true
        contentDescription = "Tabs"
        head.orientation = LinearLayout.HORIZONTAL
        head.gravity = Gravity.CENTER_VERTICAL
        head.setPadding(dp(12), 0, dp(4), 0)
        chips.orientation = LinearLayout.HORIZONTAL
        chipScroll.isHorizontalScrollBarEnabled = false
        chipScroll.addView(chips)
        head.addView(chipScroll, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        asGrid.setOnClickListener { on.view("grid") }
        asList.setOnClickListener { on.view("list") }
        head.addView(asGrid, LinearLayout.LayoutParams(dp(48), dp(48)))
        head.addView(asList, LinearLayout.LayoutParams(dp(48), dp(48)))
        grid.orientation = LinearLayout.VERTICAL
        // A lifted card is drawn wherever the finger takes it.
        grid.clipChildren = false
        grid.setPadding(dp(12), 0, dp(12), dp(12))
        scroll.addView(grid)
        scroll.overScrollMode = OVER_SCROLL_NEVER
        val column = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
        column.addView(head, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48)))
        column.addView(scroll, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
        addView(column)
    }

    /** The first tab show() drew, in a group's card too: what Enter in the bar's field goes to. */
    var first = 0L
        private set

    // The outline a lifted card draws on where it would go, from show()'s palette.
    private var accent = 0

    /** Draws Go's state: the tabs, the active one, the groups, the workspaces, in the one shown,
     *  leaving the tabs whose title or address holds every word of query. */
    fun show(palette: Palette, tabs: List<JSONObject>, active: Long, groups: List<JSONObject>,
             workspaces: List<JSONObject>, workspace: String, listed: Boolean = false, query: String = "") {
        setBackgroundColor(palette.bar)
        accent = palette.accent
        for ((b, on) in listOf(asGrid to !listed, asList to listed)) {
            b.ink = if (on) palette.icon else palette.muted
            b.press = palette.press
            b.iconSize = 18f
            b.isSelected = on
        }

        chips.removeAllViews()
        if (workspaces.size > 1) {
            for (w in workspaces) {
                val id = w.optString("id")
                val chosen = id == workspace
                val chip = LinearLayout(context).apply {
                    orientation = LinearLayout.HORIZONTAL
                    gravity = Gravity.CENTER_VERTICAL
                    setPadding(dp(12), 0, dp(12), 0)
                    background = if (chosen) rounded(palette.accentSoft, dpf(16))
                    else rounded(palette.surface, dpf(16), palette.line, dp(1))
                    isClickable = true
                    setOnClickListener { on.workspace(id) }
                    setOnLongClickListener { on.holdWorkspace(id); true }
                    isSelected = chosen
                    contentDescription = w.optString("name")
                }
                val color = w.optString("color")
                if (color.isNotEmpty()) {
                    chip.addView(View(context).apply { background = GradientDrawable().apply { shape = GradientDrawable.OVAL; setColor(palette.item(color)) } },
                        LinearLayout.LayoutParams(dp(10), dp(10)).apply { marginEnd = dp(6) })
                }
                chip.addView(label(context, 13f, palette.text, bold = true).apply { text = w.optString("name") })
                chips.addView(chip, LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, dp(48)).apply {
                    marginEnd = dp(8)
                    // The chip is 32dp high, in a 48dp target.
                    topMargin = dp(8); bottomMargin = dp(8)
                })
            }
        }

        // What the grid shows, in Go's order: a tab, or a group at its first tab. Each card
        // adds its target as it is made, so the last show's go first: cleared after them, a
        // lifted card found none and could never be dropped on another.
        unlift?.invoke()
        targets.clear()
        val items = ArrayList<View>()
        val done = HashSet<String>()
        val words = query.lowercase().split(Regex("\\s+")).filter { it.isNotEmpty() }.map { nearly(it) }
        // What was typed as it was typed, in a title or an address; only when no tab here has
        // it, every word of it, in any order, a typo forgiven.
        val typed = query.trim().lowercase()
        fun exactly(t: JSONObject) = tabLabel(t).lowercase().contains(typed) || t.optString("title").lowercase().contains(typed) || t.optString("url").lowercase().contains(typed)
        val exact = tabs.any { it.optString("workspace") == workspace && exactly(it) }
        fun matches(t: JSONObject): Boolean {
            if (exact) return exactly(t)
            val text = (tabLabel(t) + " " + t.optString("title") + " " + t.optString("url")).lowercase()
            return words.all { it.containsMatchIn(text) }
        }
        first = 0L
        for (tab in tabs) {
            val g = groups.firstOrNull { inGroup(it, tab.getLong("id")) }
            if (g == null) {
                if (tab.optString("workspace") != workspace || !matches(tab)) continue
                if (first == 0L) first = tab.getLong("id")
                items.add(if (listed) tabRow(palette, tab, active) else tabCard(palette, tab, active))
            } else if (done.add(g.getString("id"))) {
                val members = memberTabs(g, tabs)
                val found = members.firstOrNull { matches(it) }
                if ((members.firstOrNull()?.optString("workspace") ?: "") != workspace || found == null) continue
                if (first == 0L) first = found.getLong("id")
                items.add(if (listed) groupRow(palette, g, members, active) else groupCard(palette, g, members, active))
            }
        }
        grid.removeAllViews()
        if (items.isEmpty()) {
            if (words.isNotEmpty()) grid.addView(label(context, 14f, palette.muted).apply { text = "No tabs found"; gravity = Gravity.CENTER },
                LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { topMargin = dp(24) })
            return
        }
        if (listed) {
            // The rows make one rounded surface, each with its own part of it and the hairline
            // under it, so a lifted one leaves the plain background, as the web's does.
            val box = LinearLayout(context).apply {
                orientation = LinearLayout.VERTICAL
                clipChildren = false
            }
            for ((i, item) in items.withIndex()) {
                // The first row's top corners and the last's bottom ones are the surface's, 12dp.
                // An outline rounds all four or none, so it runs past an edge that stays square.
                val past = dpf(12).toInt()
                item.outlineProvider = object : android.view.ViewOutlineProvider() {
                    override fun getOutline(view: View, outline: android.graphics.Outline) =
                        outline.setRoundRect(0, if (i == 0) 0 else -past, view.width, view.height + if (i == items.lastIndex) 0 else past, dpf(12))
                }
                item.clipToOutline = true
                box.addView(item, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48) + if (i == items.lastIndex) 0 else 1))
            }
            grid.addView(box, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT))
            return
        }
        var row: LinearLayout? = null
        for ((i, item) in items.withIndex()) {
            if (i % 2 == 0) {
                row = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; clipChildren = false }
                grid.addView(row, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { if (i > 0) topMargin = dp(12) })
            }
            row!!.addView(item, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f).apply { if (i % 2 == 1) marginStart = dp(12) })
        }
        if (items.size % 2 == 1) row!!.addView(View(context), LinearLayout.LayoutParams(0, 1, 1f).apply { marginStart = dp(12) })
    }

    // A word as typed, or with one typo past its first letter, as the web's search forgives
    // (filter.js): a letter wrong, missing, too many, or two the wrong way round.
    private fun nearly(word: String): Regex {
        val forms = arrayListOf(Regex.escape(word))
        if (word.length >= 3) for (i in 1 until word.length) {
            val before = Regex.escape(word.substring(0, i))
            val after = Regex.escape(word.substring(i + 1))
            forms.add("$before.?$after")
            forms.add(before + "." + Regex.escape(word.substring(i)))
            if (i + 1 < word.length) forms.add(before + Regex.escape("${word[i + 1]}${word[i]}") + Regex.escape(word.substring(i + 2)))
        }
        return Regex(forms.joinToString("|"))
    }

    private fun card(palette: Palette, ring: Boolean, groupColor: Int?): LinearLayout =
        object : LinearLayout(context) {
            private val bar = Paint()
            override fun dispatchDraw(canvas: Canvas) {
                super.dispatchDraw(canvas)
                // A group's colour along the card's top, 4dp, inside its rounded corners.
                if (groupColor != null) {
                    bar.color = groupColor
                    canvas.save()
                    val clip = android.graphics.Path().apply { addRoundRect(0f, 0f, width.toFloat(), height.toFloat(), dpf(12), dpf(12), android.graphics.Path.Direction.CW) }
                    canvas.clipPath(clip)
                    canvas.drawRect(0f, 0f, width.toFloat(), dpf(4), bar)
                    canvas.restore()
                }
            }
        }.apply {
            orientation = LinearLayout.VERTICAL
            background = rounded(palette.surface, dpf(12), if (ring) palette.accent else palette.line, if (ring) dp(2) else dp(1))
            clipToOutline = true
            isClickable = true
        }

    private fun topRow(palette: Palette, title: String, closeName: String, onClose: () -> Unit): LinearLayout {
        val top = LinearLayout(context).apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(12), 0, 0, 0)
        }
        top.addView(label(context, 13f, palette.text, bold = true).apply { text = title }, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        val close = IconButton(context, "close", closeName).apply {
            ink = palette.icon; press = palette.press; iconSize = 16f
            setOnClickListener { onClose() }
        }
        top.addView(close, LinearLayout.LayoutParams(dp(48), dp(48)))
        return top
    }

    private fun body(palette: Palette): FrameLayout = object : FrameLayout(context) {
        // 5:4, as the web card's body.
        override fun onMeasure(w: Int, h: Int) {
            val width = MeasureSpec.getSize(w)
            super.onMeasure(w, MeasureSpec.makeMeasureSpec(width * 4 / 5, MeasureSpec.EXACTLY))
        }
    }.apply { background = rounded(palette.accentTint, dpf(8)) }

    private fun host(palette: Palette, text: String) = label(context, 12f, palette.muted).apply {
        this.text = text
        gravity = Gravity.CENTER_VERTICAL
        setPadding(dp(12), 0, dp(12), 0)
    }

    private fun tabCard(palette: Palette, tab: JSONObject, active: Long): View {
        val id = tab.getLong("id")
        val name = tabLabel(tab)
        val c = card(palette, id == active, null)
        c.addView(topRow(palette, name, "Close $name") { on.closeTab(id) }, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48)))
        val b = body(palette)
        b.addView(FaviconView(context, palette, 32f).apply { set(tab) }, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        if (soundOf(tab).isNotEmpty()) b.addView(SoundButton(context, palette, tab, true) { on.mute(tab) }, LayoutParams(dp(48), dp(48), Gravity.BOTTOM or Gravity.END))
        c.addView(b, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { marginStart = dp(8); marginEnd = dp(8) })
        c.addView(host(palette, if (tab.optBoolean("document")) "File" else tab.optString("url").let { if (it.isEmpty()) "New tab" else hostOf(it) }), LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(28)))
        // A tab, to a screen reader and the driver: its label, selected while active.
        c.contentDescription = name
        c.isSelected = id == active
        c.accessibilityDelegate = object : AccessibilityDelegate() {
            override fun onInitializeAccessibilityNodeInfo(host: View, info: AccessibilityNodeInfo) {
                super.onInitializeAccessibilityNodeInfo(host, info)
                info.className = "android.widget.TabWidget"
                info.isSelected = id == active
            }
        }
        c.setOnClickListener { on.pick(id) }
        // The long press is TalkBack's; a finger's is the lift's, a moment sooner.
        c.setOnLongClickListener { on.card(id); true }
        targets.add(c to Target(id, null))
        gesture(c, close = { on.closeTab(id) }, menu = { on.card(id) }) { t ->
            if (t.group != null) on.dropTab(id, 0, t.group) else if (t.tab != id) on.dropTab(id, t.tab, null)
        }
        return c
    }

    // A row of the list: 48dp, with a 3dp mark on its start edge, the accent for the active
    // tab or a group's colour, and a hairline along its foot, but for the last.
    private fun row(palette: Palette, edge: Int?): LinearLayout =
        object : LinearLayout(context) {
            private val bar = Paint()
            override fun dispatchDraw(canvas: Canvas) {
                super.dispatchDraw(canvas)
                if (edge != null) {
                    bar.color = edge
                    canvas.drawRect(0f, 0f, dpf(3), height.toFloat(), bar)
                }
                val list = parent as? ViewGroup ?: return
                if (list.getChildAt(list.childCount - 1) === this) return
                bar.color = palette.line
                canvas.drawRect(0f, height - 1f, width.toFloat(), height.toFloat(), bar)
            }
        }.apply {
            orientation = LinearLayout.HORIZONTAL
            gravity = Gravity.CENTER_VERTICAL
            setPadding(dp(12), 0, 0, 0)
            isClickable = true
            background = android.graphics.drawable.StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_pressed), android.graphics.drawable.ColorDrawable(palette.press))
                addState(intArrayOf(), android.graphics.drawable.ColorDrawable(palette.surface))
            }
        }

    private fun tabRow(palette: Palette, tab: JSONObject, active: Long): View {
        val id = tab.getLong("id")
        val name = tabLabel(tab)
        val r = row(palette, if (id == active) palette.accent else null)
        r.addView(FaviconView(context, palette, 24f).apply { set(tab) }, LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(10) })
        r.addView(label(context, 14f, palette.text).apply { text = name }, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        val url = tab.optString("url")
        // Its sound mark takes its address's place, as the web list's does.
        if (soundOf(tab).isNotEmpty()) r.addView(SoundButton(context, palette, tab, false) { on.mute(tab) }, LinearLayout.LayoutParams(dp(48), dp(48)))
        else if (url.isNotEmpty()) r.addView(label(context, 12f, palette.muted).apply { text = hostOf(url); maxWidth = dp(160) },
            LinearLayout.LayoutParams(LayoutParams.WRAP_CONTENT, LayoutParams.WRAP_CONTENT).apply { marginStart = dp(8) })
        r.addView(IconButton(context, "close", "Close $name").apply {
            ink = palette.icon; press = palette.press; iconSize = 16f
            setOnClickListener { on.closeTab(id) }
        }, LinearLayout.LayoutParams(dp(48), dp(48)))
        r.contentDescription = name
        r.isSelected = id == active
        r.accessibilityDelegate = object : AccessibilityDelegate() {
            override fun onInitializeAccessibilityNodeInfo(host: View, info: AccessibilityNodeInfo) {
                super.onInitializeAccessibilityNodeInfo(host, info)
                info.className = "android.widget.TabWidget"
                info.isSelected = id == active
            }
        }
        r.setOnClickListener { on.pick(id) }
        r.setOnLongClickListener { on.card(id); true }
        targets.add(r to Target(id, null))
        gesture(r, close = { on.closeTab(id) }, menu = { on.card(id) }) { t ->
            if (t.group != null) on.dropTab(id, 0, t.group) else if (t.tab != id) on.dropTab(id, t.tab, null)
        }
        return r
    }

    private fun groupRow(palette: Palette, g: JSONObject, members: List<JSONObject>, active: Long): View {
        val id = g.getString("id")
        val name = groupLabel(g)
        val color = palette.item(g.optString("color", "#34404f"))
        val r = row(palette, color)
        r.addView(View(context).apply { background = rounded(Palette.alpha(color, 0.35f), dpf(7)) }, LinearLayout.LayoutParams(dp(24), dp(24)).apply { marginEnd = dp(10) })
        r.addView(label(context, 14f, palette.text, bold = members.any { it.getLong("id") == active }).apply { text = name }, LinearLayout.LayoutParams(0, LayoutParams.WRAP_CONTENT, 1f))
        r.addView(label(context, 12f, palette.muted).apply { text = Switcher.tabCount(members.size) })
        r.addView(IconView(context, "chevron", palette.muted, 16f), LinearLayout.LayoutParams(dp(48), dp(48)))
        asButton(r, groupName(g, name, members.size))
        r.setOnClickListener { on.group(id) }
        r.setOnLongClickListener { on.holdGroup(id); true }
        targets.add(r to Target(members.firstOrNull()?.getLong("id") ?: 0L, id))
        gesture(r, close = { on.closeGroup(id) }, menu = { on.holdGroup(id) }) { t ->
            if (t.group != id && t.tab != 0L) on.moveGroup(id, t.tab)
        }
        return r
    }

    private fun groupCard(palette: Palette, g: JSONObject, members: List<JSONObject>, active: Long): View {
        val id = g.getString("id")
        val name = groupLabel(g)
        val c = card(palette, members.any { it.getLong("id") == active }, palette.item(g.optString("color", "#34404f")))
        c.addView(topRow(palette, name, "Close group $name") { on.closeGroup(id) }, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(48)).apply { topMargin = dp(4) })
        val b = body(palette)
        // Up to four of its tabs' favicons, two by two, as pictures: the card is one tap, to
        // the group's sheet, where each tab is a whole row.
        val cluster = LinearLayout(context).apply {
            orientation = LinearLayout.VERTICAL
            setPadding(dp(8), dp(8), dp(8), dp(8))
            importantForAccessibility = IMPORTANT_FOR_ACCESSIBILITY_NO_HIDE_DESCENDANTS
        }
        for (r in 0 until 2) {
            val line = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL }
            for (k in 0 until 2) {
                val tab = members.getOrNull(r * 2 + k)
                val cell = FaviconView(context, palette, 28f).apply { badge = palette.surface }
                if (tab != null) {
                    cell.set(tab)
                } else {
                    cell.visibility = INVISIBLE
                }
                line.addView(cell, LinearLayout.LayoutParams(0, LayoutParams.MATCH_PARENT, 1f))
            }
            cluster.addView(line, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, 0, 1f))
        }
        b.addView(cluster, LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.MATCH_PARENT))
        c.addView(b, LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, LayoutParams.WRAP_CONTENT).apply { marginStart = dp(8); marginEnd = dp(8) })
        c.addView(host(palette, if (g.optString("name").isNotEmpty()) Switcher.tabCount(members.size) else ""), LinearLayout.LayoutParams(LayoutParams.MATCH_PARENT, dp(28)))
        asButton(c, groupName(g, name, members.size))
        c.setOnClickListener { on.group(id) }
        c.setOnLongClickListener { on.holdGroup(id); true }
        targets.add(c to Target(members.firstOrNull()?.getLong("id") ?: 0L, id))
        gesture(c, close = { on.closeGroup(id) }, menu = { on.holdGroup(id) }) { t ->
            if (t.group != id && t.tab != 0L) on.moveGroup(id, t.tab)
        }
        return c
    }

    // A card's gestures, as the web shell's gesture.js, each showing how far it has gone
    // (docs/ux-guide.md, "Swipes and drags"): a swipe sideways follows the finger at full
    // opacity, over its neighbour; past a third of its width it is armed, its contents at half,
    // with a tick, and back short it isn't; let go armed, or flung, it slides out and closes; short, it eases back. Held still
    // for a moment it lifts, and let go where it is it opens its menu; moved, it follows the
    // finger, the card under it outlined in the accent with a tick as the one it would go to,
    // and let go over it, drop gets that card's target; over none, it eases back. A tap is left
    // to the card's own click. The slop and the fling are SwipeAway's.
    @SuppressLint("ClickableViewAccessibility")
    private fun gesture(v: View, close: () -> Unit, menu: () -> Unit, drop: (Target) -> Unit) {
        val slop = dpf(SwipeAway.SLOP)
        var x0 = 0f
        var y0 = 0f
        var armed = false
        var lastAt = 0L
        var lastX = 0f
        var speed = 0f
        // A lifted card is drawn in the window's overlay, a picture of it taken as it lifts,
        // its shadow in it, so neither the scroll nor a row cuts it off anywhere on screen: in
        // the grid, the last row's bottom did. The card stays in its place unseen, and keeps
        // the finger's touches.
        var root: View? = null
        var ghost: android.graphics.drawable.BitmapDrawable? = null
        val pad = dp(16)
        // Where the card was in the window, the finger on it as it lifted, how far it has
        // gone, its scale around the finger, and its alpha.
        var homeX = 0f
        var homeY = 0f
        var px = 0f
        var py = 0f
        var gx = 0f
        var gy = 0f
        var gs = 1f
        var ga = 255
        var anim: android.animation.ValueAnimator? = null
        fun place() {
            val g = ghost ?: return
            val l = homeX + gx + px - px * gs
            val t = homeY + gy + py - py * gs
            val m = pad * gs
            g.setBounds((l - m).toInt(), (t - m).toInt(), (l + v.width * gs + m).toInt(), (t + v.height * gs + m).toInt())
            g.alpha = ga
            g.invalidateSelf()
            root?.invalidate()
        }
        // To a scale, or with end set, to a place, a scale and an alpha, then end.
        fun glide(s: Float, ms: Long, to: Triple<Float, Float, Int>? = null, end: (() -> Unit)? = null) {
            anim?.cancel()
            val fx = gx
            val fy = gy
            val fs = gs
            val fa = ga
            var cancelled = false
            anim = android.animation.ValueAnimator.ofFloat(0f, 1f).apply {
                duration = ms
                interpolator = Motion.ease
                addUpdateListener {
                    val f = it.animatedValue as Float
                    gs = fs + (s - fs) * f
                    if (to != null) {
                        gx = fx + (to.first - fx) * f
                        gy = fy + (to.second - fy) * f
                        ga = (fa + (to.third - fa) * f).toInt()
                    }
                    place()
                }
                addListener(object : android.animation.AnimatorListenerAdapter() {
                    override fun onAnimationCancel(a: android.animation.Animator) { cancelled = true }
                    override fun onAnimationEnd(a: android.animation.Animator) { if (!cancelled) end?.invoke() }
                })
                start()
            }
        }
        // The card a lifted one is over, outlined as where it would go.
        var over: View? = null
        // The picture out of the overlay and the card shown. A glide still going runs to its
        // end, so a drop show() overtakes still groups.
        fun gone() {
            ghost?.let { root?.overlay?.remove(it) }
            ghost = null
            root = null
            over?.foreground = null
            over = null
            v.alpha = 1f
            unlift = null
        }
        fun outline(card: View?) {
            if (card === over) return
            over?.foreground = null
            over = card
            // Over a target the lifted card shrinks to 0.6 around the finger, so most of the
            // target shows, as a home screen's icon over a folder; off one, it is lifted again.
            glide(if (card != null) 0.6f else 1.04f, if (Motion.ms(context) == 0L) 0L else 100L)
            if (card == null) return
            // The target outlined in the accent, its surface washed in it at 8%.
            val ring = rounded(Palette.alpha(accent, 0.08f), dpf(12), accent, dp(2))
            card.foreground = ring
            android.animation.ObjectAnimator.ofInt(ring, "alpha", 0, 255).setDuration(100).start()
            v.performHapticFeedback(android.view.HapticFeedbackConstants.CLOCK_TICK)
        }
        fun under(x: Float, y: Float): Pair<View, Target>? {
            val at = IntArray(2)
            return targets.firstOrNull { (card, _) ->
                card !== v && card.isShown && run {
                    card.getLocationOnScreen(at)
                    x >= at[0] && x < at[0] + card.width && y >= at[1] && y < at[1] + card.height
                }
            }
        }
        // '', 'swipe' or 'lift'; and whether the press was let go to the scroll.
        var mode = ""
        val lift = Runnable {
            mode = "lift"
            v.cancelLongPress()
            v.isPressed = false
            v.parent.requestDisallowInterceptTouchEvent(true)
            // A picture still easing back from the last lift goes first.
            anim?.cancel()
            gone()
            val bmp = android.graphics.Bitmap.createBitmap(v.width + 2 * pad, v.height + 2 * pad, android.graphics.Bitmap.Config.ARGB_8888)
            val c = Canvas(bmp)
            // The shadow an 8dp elevation casts, under its 12dp corners.
            val shade = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = android.graphics.Color.WHITE; setShadowLayer(dpf(8), 0f, dpf(3), 0x40000000) }
            c.drawRoundRect(pad.toFloat(), pad.toFloat(), (pad + v.width).toFloat(), (pad + v.height).toFloat(), dpf(12), dpf(12), shade)
            c.translate(pad.toFloat(), pad.toFloat())
            // Cut to a card's 12dp corners, the web's 12px (Switcher.svelte, .card): a row of
            // the list is square.
            val face = android.graphics.Bitmap.createBitmap(v.width, v.height, android.graphics.Bitmap.Config.ARGB_8888)
            v.draw(Canvas(face))
            val cut = Paint(Paint.ANTI_ALIAS_FLAG).apply { shader = android.graphics.BitmapShader(face, android.graphics.Shader.TileMode.CLAMP, android.graphics.Shader.TileMode.CLAMP) }
            c.drawRoundRect(0f, 0f, v.width.toFloat(), v.height.toFloat(), dpf(12), dpf(12), cut)
            val r = v.rootView
            val ra = IntArray(2)
            val at = IntArray(2)
            r.getLocationOnScreen(ra)
            v.getLocationOnScreen(at)
            homeX = (at[0] - ra[0]).toFloat()
            homeY = (at[1] - ra[1]).toFloat()
            px = x0 - at[0]
            py = y0 - at[1]
            gx = 0f; gy = 0f; gs = 1f; ga = 255
            root = r
            ghost = android.graphics.drawable.BitmapDrawable(resources, bmp).also { r.overlay.add(it) }
            unlift = ::gone
            place()
            v.alpha = 0f
            // It grows, and over a target shrinks, around the finger.
            glide(1.04f, Motion.ms(context) / 2)
            v.performHapticFeedback(android.view.HapticFeedbackConstants.LONG_PRESS)
        }
        // Armed, its contents fade, its surface staying solid over the neighbour it may cross:
        // a card at half over another mixed the two cards' words.
        fun contents(a: Float, ms: Long) {
            val g = v as? android.view.ViewGroup ?: return
            for (i in 0 until g.childCount) g.getChildAt(i).animate().alpha(a).setDuration(ms).start()
        }
        fun settle() {
            outline(null)
            armed = false
            v.animate().translationX(0f).translationY(0f).scaleX(1f).scaleY(1f).alpha(1f)
                .setDuration(Motion.ms(context)).setInterpolator(Motion.ease).start()
            contents(1f, Motion.ms(context))
            v.translationZ = 0f
        }
        v.setOnTouchListener { view, e ->
            when (e.actionMasked) {
                MotionEvent.ACTION_DOWN -> {
                    x0 = e.rawX; y0 = e.rawY; mode = ""
                    armed = false
                    lastAt = e.eventTime; lastX = e.rawX; speed = 0f
                    view.postDelayed(lift, 350)
                }
                MotionEvent.ACTION_MOVE -> {
                    val dx = e.rawX - x0
                    val dy = e.rawY - y0
                    if (mode == "" && Math.hypot(dx.toDouble(), dy.toDouble()) > slop) {
                        view.removeCallbacks(lift)
                        if (abs(dx) > 2 * abs(dy)) {
                            mode = "swipe"
                            // Over the neighbour it may cross.
                            view.translationZ = dpf(1)
                            view.parent.requestDisallowInterceptTouchEvent(true)
                            view.cancelLongPress()
                            view.isPressed = false
                        } else {
                            mode = "scroll"
                        }
                    }
                    when (mode) {
                        "swipe" -> {
                            if (e.eventTime > lastAt) speed = (e.rawX - lastX) / dpf(1) / (e.eventTime - lastAt)
                            lastAt = e.eventTime
                            lastX = e.rawX
                            // With reduced motion it doesn't follow, nor arm: let go past a third, it closes.
                            if (Motion.ms(context) > 0L) {
                                view.translationX = dx
                                val on = abs(dx) > view.width / 3f
                                if (on != armed) {
                                    armed = on
                                    contents(if (on) 0.5f else 1f, 100)
                                    if (on) view.performHapticFeedback(android.view.HapticFeedbackConstants.CLOCK_TICK)
                                }
                            }
                        }
                        "lift" -> {
                            gx = dx
                            gy = dy
                            place()
                            outline(under(e.rawX, e.rawY)?.first)
                        }
                    }
                }
                MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> {
                    view.removeCallbacks(lift)
                    val dx = e.rawX - x0
                    val dy = e.rawY - y0
                    val was = mode
                    mode = ""
                    val up = e.actionMasked == MotionEvent.ACTION_UP
                    when (was) {
                        "swipe" -> {
                            val flung = e.eventTime - lastAt <= SwipeAway.STOPPED && abs(speed) > SwipeAway.FLING && Math.signum(speed) == Math.signum(dx)
                            if (up && (abs(dx) > view.width / 3f || flung)) {
                                armed = false
                                view.animate().translationX(if (dx > 0) view.width * 1.2f else -view.width * 1.2f).alpha(0f)
                                    .setDuration(Motion.ms(context)).setInterpolator(Motion.ease).withEndAction { close() }.start()
                            } else settle()
                            return@setOnTouchListener true
                        }
                        "lift" -> {
                            val target = if (up && Math.hypot(dx.toDouble(), dy.toDouble()) >= dpf(12)) under(e.rawX, e.rawY) else null
                            if (target == null) {
                                // Back to its place, then the card shows again.
                                over?.foreground = null
                                over = null
                                glide(1f, Motion.ms(context), Triple(0f, 0f, 255)) { gone() }
                                if (up && Math.hypot(dx.toDouble(), dy.toDouble()) < dpf(12)) menu()
                                return@setOnTouchListener true
                            }
                            // It shrinks into the target and is gone; the target becomes the group's:
                            // the finger's point on it goes to the target's middle.
                            val ra = IntArray(2)
                            val at = IntArray(2)
                            (root ?: view.rootView).getLocationOnScreen(ra)
                            target.first.getLocationOnScreen(at)
                            val toX = at[0] - ra[0] + target.first.width / 2f - homeX - px
                            val toY = at[1] - ra[1] + target.first.height / 2f - homeY - py
                            glide(0f, Motion.ms(context), Triple(toX, toY, 0)) {
                                gone()
                                drop(target.second)
                            }
                            return@setOnTouchListener true
                        }
                    }
                }
            }
            mode == "swipe" || mode == "lift"
        }
    }

    companion object {
        fun inGroup(g: JSONObject, tab: Long): Boolean {
            val ids = g.optJSONArray("tabs") ?: return false
            for (i in 0 until ids.length()) if (ids.getLong(i) == tab) return true
            return false
        }

        fun memberTabs(g: JSONObject, tabs: List<JSONObject>): List<JSONObject> {
            val ids = g.optJSONArray("tabs") ?: return emptyList()
            return (0 until ids.length()).mapNotNull { i -> tabs.firstOrNull { it.getLong("id") == ids.getLong(i) } }
        }

        /** How many tabs, in words: "1 tab", "3 tabs". A group keeps its last tab. */
        fun tabCount(n: Int): String = if (n == 1) "1 tab" else "$n tabs"

        /** A group's card or row to TalkBack: Group, its label, and for a named one its count. */
        fun groupName(g: JSONObject, label: String, n: Int): String =
            if (g.optString("name").isNotEmpty()) "Group $label, ${tabCount(n)}" else "Group $label"

        /** What a group is called: its name, else how many tabs it has. */
        fun groupLabel(g: JSONObject): String =
            g.optString("name").ifEmpty { tabCount(g.optJSONArray("tabs")?.length() ?: 0) }
    }
}
