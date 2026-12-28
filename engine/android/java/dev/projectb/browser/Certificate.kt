package dev.projectb.browser

import android.content.Context
import android.graphics.Typeface
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup
import android.widget.LinearLayout
import android.widget.ScrollView
import android.widget.TextView
import org.json.JSONArray
import org.json.JSONObject

// A certificate notice's View certificate in the native Mobile shell (docs/cert-error-page.md),
// as the web Mobile shell's CertificateSheet and sdk/certificate.js: whether it is valid, the
// chain to choose from, root down to the site, the chosen one's fields with Copy on the serial
// and fingerprint, its names, and Copy all. Go words it all: tab.certificate is {valid,
// problem, chain}, each of the chain {name, org, issuerName, issuerOrg, validFrom,
// validUntil, expired, notYetValid, names, key, serial, sha256}.

/** One certificate's rows, as certificateFields: label, value, the line under it, red, hex, Copy. */
private class CertField(val label: String, val value: String, val sub: String = "", val danger: Boolean = false,
                        val mono: Boolean = false, val copy: Boolean = false)

private fun certFields(c: JSONObject): List<CertField> {
    val rows = mutableListOf(
        CertField("Issued to", c.optString("name"), c.optString("org")),
        CertField("Issued by", c.optString("issuerName"), c.optString("issuerOrg")),
        CertField("Valid from", c.optString("validFrom"), if (c.optBoolean("notYetValid")) "Not valid yet" else "", danger = c.optBoolean("notYetValid")),
        CertField("Valid until", if (c.optBoolean("expired")) "${c.optString("validUntil")} (expired)" else c.optString("validUntil"), danger = c.optBoolean("expired")),
    )
    if (c.optString("key").isNotEmpty()) rows.add(CertField("Key", c.optString("key")))
    rows.add(CertField("Serial number", c.optString("serial"), mono = true, copy = true))
    rows.add(CertField("SHA-256 fingerprint", c.optString("sha256"), mono = true, copy = true))
    return rows
}

private fun names(c: JSONObject): List<String> {
    val a = c.optJSONArray("names") ?: JSONArray()
    return (0 until a.length()).map { a.optString(it) }
}

/** The whole certificate as text, for Copy all, as certificateText. */
fun certificateText(cert: JSONObject, host: String): String {
    val chain = cert.optJSONArray("chain") ?: JSONArray()
    val out = mutableListOf<String>()
    if (host.isNotEmpty()) {
        out.add("Certificate of $host" + if (cert.optBoolean("valid")) "" else ": not valid, ${cert.optString("problem")}")
        out.add("")
    }
    for (i in 0 until chain.length()) {
        val c = chain.getJSONObject(i)
        val root = i == chain.length() - 1 && c.optString("name") == c.optString("issuerName")
        out.add(if (i == 0) c.optString("name") else "${if (root) "Root" else "Issuer"}: ${c.optString("name")}")
        for (f in certFields(c)) out.add("  ${f.label}: ${f.value}" + if (f.sub.isNotEmpty()) ", ${f.sub}" else "")
        val n = names(c)
        if (n.isNotEmpty()) out.add("  Names: ${n.joinToString(", ")}")
        out.add("")
    }
    return out.joinToString("\n").trim()
}

private val titleFace: Typeface = Typeface.create(Typeface.DEFAULT, 600, false)

// Its body scrolls inside the sheet, which is never taller than most of the screen.
private class Capped(context: Context) : ScrollView(context) {
    override fun onMeasure(widthSpec: Int, heightSpec: Int) {
        val most = (resources.displayMetrics.heightPixels * 0.75f).toInt()
        val given = MeasureSpec.getSize(heightSpec)
        val h = if (MeasureSpec.getMode(heightSpec) == MeasureSpec.UNSPECIFIED) most else minOf(given, most)
        super.onMeasure(widthSpec, MeasureSpec.makeMeasureSpec(h, MeasureSpec.AT_MOST))
    }
}

// A text button in accent words, 48dp high, as the web sheet's Copy.
private fun certButton(context: Context, palette: Palette, text: String, run: (TextView) -> Unit): TextView =
    label(context, 14f, palette.accent, bold = true).apply {
        this.text = text
        gravity = Gravity.CENTER
        minWidth = dp(48)
        setPadding(dp(12), 0, dp(12), 0)
        isClickable = true
        background = android.graphics.drawable.StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_pressed), rounded(palette.press, dpf(8)))
        }
        setOnClickListener { run(this) }
    }

// Says Copied in its place for a moment, then its own word and name again.
private fun copied(b: TextView, word: String, name: String) {
    b.text = "Copied"
    b.contentDescription = "Copied"
    (b.tag as? Runnable)?.let { b.removeCallbacks(it) }
    val again = Runnable { b.text = word; b.contentDescription = name }
    b.tag = again
    b.postDelayed(again, 1500)
}

/**
 * The certificate's sheet: back runs on its Back, as on the sheet's own close and the phone's
 * back key, all to the notice; copy puts text on the clipboard through Go.
 */
fun certificateSheet(s: Sheet, palette: Palette, cert: JSONObject, host: String, back: () -> Unit, copy: (String) -> Unit) {
    val context = s.context
    val chain = cert.optJSONArray("chain") ?: JSONArray()
    if (chain.length() == 0) return

    // Back and the title on one 48dp line.
    val headRow = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL }
    headRow.setPadding(headRow.dp(4), 0, headRow.dp(20), headRow.dp(4))
    val backButton = IconView(context, "back", palette.icon).apply {
        isClickable = true
        background = android.graphics.drawable.StateListDrawable().apply {
            addState(intArrayOf(android.R.attr.state_pressed), rounded(palette.press, dpf(24)))
        }
        setOnClickListener { back() }
    }
    asButton(backButton, "Back")
    headRow.addView(backButton, LinearLayout.LayoutParams(headRow.dp(48), headRow.dp(48)))
    headRow.addView(label(context, 16f, palette.text).apply { text = "Certificate"; typeface = titleFace })
    s.content.addView(headRow)

    val body = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    val scroll = Capped(context).apply { isVerticalScrollBarEnabled = true; isNestedScrollingEnabled = true; addView(body) }
    s.content.addView(scroll, LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT))

    // Whether it is valid.
    val valid = cert.optBoolean("valid")
    val statusColor = if (valid) palette.muted else palette.danger
    val status = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.TOP }
    status.setPadding(status.dp(20), status.dp(4), status.dp(20), status.dp(12))
    status.addView(IconView(context, if (valid) "lock" else "warn", if (valid) palette.icon else palette.danger, 18f),
        LinearLayout.LayoutParams(status.dp(20), status.dp(20)).apply { marginEnd = status.dp(8) })
    status.addView(TextView(context).apply {
        setTextSize(TypedValue.COMPLEX_UNIT_DIP, 13f)
        setTextColor(statusColor)
        text = if (valid) "Valid, and from an authority this device trusts" else "Not valid: ${cert.optString("problem")}"
    }, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
    body.addView(status)

    val chainBox = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    val fieldsBox = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
    var chosen = 0

    fun line() = View(context).apply {
        setBackgroundColor(palette.line)
        layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, 1)
    }

    fun drawFields(all: Boolean = false) {
        fieldsBox.removeAllViews()
        val c = chain.getJSONObject(chosen)
        for (f in certFields(c)) {
            val row = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.TOP }
            row.setPadding(row.dp(20), row.dp(8), row.dp(8), row.dp(8))
            val words = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
            words.addView(label(context, 12f, palette.muted).apply { text = f.label })
            words.addView(TextView(context).apply {
                setTextSize(TypedValue.COMPLEX_UNIT_DIP, if (f.mono) 13f else 14f)
                setTextColor(if (f.danger) palette.danger else palette.text)
                if (f.mono) {
                    // Hex in colon pairs, breaking only between pairs and never cut short:
                    // people compare fingerprints by eye.
                    typeface = Typeface.MONOSPACE
                    text = f.value.replace(":", ":​")
                    setLineSpacing(0f, 1.3f)
                } else text = f.value
            })
            if (f.sub.isNotEmpty()) words.addView(label(context, 12f, palette.muted).apply { text = f.sub; setSingleLine(false) })
            row.addView(words, LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
            if (f.copy) {
                val b = certButton(context, palette, "Copy") { b -> copy(f.value); copied(b, "Copy", "Copy ${f.label}") }
                asButton(b, "Copy ${f.label}")
                row.addView(b, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, row.dp(48)))
            }
            fieldsBox.addView(row)
        }
        val n = names(c)
        if (n.isNotEmpty()) {
            val box = LinearLayout(context).apply { orientation = LinearLayout.VERTICAL }
            box.setPadding(box.dp(20), box.dp(8), box.dp(20), box.dp(8))
            box.addView(label(context, 12f, palette.muted).apply { text = "Names it covers" })
            val shown = if (all) n else n.take(4)
            for (name in shown) box.addView(TextView(context).apply {
                setTextSize(TypedValue.COMPLEX_UNIT_DIP, 14f)
                setTextColor(palette.text)
                text = name
            })
            if (n.size > shown.size) {
                val more = certButton(context, palette, "and ${n.size - shown.size} more") { drawFields(all = true) }
                more.setPadding(0, 0, more.dp(12), 0)
                more.gravity = Gravity.CENTER_VERTICAL or Gravity.START
                asButton(more, more.text.toString())
                box.addView(more, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, box.dp(48)))
            }
            fieldsBox.addView(box)
        }
    }

    // The chain as a path from the root down to the site, each a step in from the one above;
    // choosing one shows its fields in place.
    fun drawChain() {
        chainBox.removeAllViews()
        if (chain.length() < 2) return
        chainBox.addView(line())
        for (i in chain.length() - 1 downTo 0) {
            val e = chain.getJSONObject(i)
            val depth = chain.length() - 1 - i
            val role = if (i == 0) "This site" else if (i == chain.length() - 1) "Root" else "Issuer"
            val row = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.CENTER_VERTICAL }
            // An inset, rounded row, as the web sheet's, its text where the fields' is.
            row.setPadding(row.dp(12 + depth * 16), 0, row.dp(12), 0)
            row.minimumHeight = row.dp(48)
            row.isClickable = true
            row.isSelected = i == chosen
            row.background = android.graphics.drawable.StateListDrawable().apply {
                addState(intArrayOf(android.R.attr.state_pressed), rounded(palette.press, row.dpf(8)))
                addState(intArrayOf(android.R.attr.state_selected), rounded(palette.accentSoft, row.dpf(8)))
            }
            row.layoutParams = LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply {
                marginStart = row.dp(8); marginEnd = row.dp(8)
                if (i == chain.length() - 1) topMargin = row.dp(6)
                if (i == 0) bottomMargin = row.dp(6)
            }
            row.addView(label(context, 14f, palette.text, bold = i == chosen).apply { text = e.optString("name") },
                LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1f))
            row.addView(label(context, 12f, palette.muted).apply { text = role },
                LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT).apply { marginStart = row.dp(8) })
            asButton(row, "${e.optString("name")}, $role")
            row.setOnClickListener {
                chosen = i
                drawChain()
                drawFields()
            }
            chainBox.addView(row)
        }
    }

    drawChain()
    drawFields()
    body.addView(chainBox)
    body.addView(line())
    body.addView(fieldsBox)

    // Copy all at the foot.
    val foot = LinearLayout(context).apply { orientation = LinearLayout.HORIZONTAL; gravity = Gravity.END }
    foot.setPadding(foot.dp(8), foot.dp(4), foot.dp(12), 0)
    val all = certButton(context, palette, "Copy all") { b -> copy(certificateText(cert, host)); copied(b, "Copy all", "Copy all") }
    asButton(all, "Copy all")
    foot.addView(all, LinearLayout.LayoutParams(ViewGroup.LayoutParams.WRAP_CONTENT, foot.dp(48)))
    s.content.addView(line())
    s.content.addView(foot)
}
