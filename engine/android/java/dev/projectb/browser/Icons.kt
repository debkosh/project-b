package dev.projectb.browser

import android.graphics.Canvas
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import kotlin.math.PI
import kotlin.math.abs
import kotlin.math.acos
import kotlin.math.sqrt

/**
 * The native Mobile shell's line icons: the web Mobile shell's own (its Icon.svelte), the same
 * SVG path data on a 24-unit box, drawn at a 1.5-unit round stroke in the colour around them,
 * so the two shells show the same icons.
 */
object Icons {
    val paths = mapOf(
        "back" to "M15 5l-7 7 7 7",
        "forward" to "M9 5l7 7-7 7",
        "history" to "M12 20a8 8 0 1 0-8-8M4 7v5h5M12 8v4l3 2",
        "reload" to "M19 12a7 7 0 1 1-2.05-4.95M19 4.5V8h-3.5",
        "stop" to "M6 6l12 12M18 6L6 18",
        "plus" to "M12 5v14M5 12h14",
        "close" to "M7 7l10 10M17 7L7 17",
        "lock" to "M7.5 11V8.5a4.5 4.5 0 0 1 9 0V11M6.5 11h11v8h-11z",
        "warn" to "M12 4l8.5 15h-17zM12 10v4M12 16.8h.01",
        "search" to "M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.5 15.5L20 20",
        "globe" to "M12 20a8 8 0 1 0 0-16 8 8 0 0 0 0 16zM4 12h16M12 4c2.2 2.2 3.2 5 3.2 8s-1 5.8-3.2 8c-2.2-2.2-3.2-5-3.2-8s1-5.8 3.2-8z",
        "fill" to "M7 7h7M7 7v7M7 7l10 10",
        "fillDown" to "M7 17h7M7 17v-7M7 17l10-10",
        "settings" to "M12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM19.4 13.5l1.6 1.2-2 3.4-1.9-.7a7 7 0 0 1-2 1.2L14.8 21h-4l-.3-2a7 7 0 0 1-2-1.2l-1.9.7-2-3.4 1.6-1.2a7 7 0 0 1 0-2.4L4.6 9.9l2-3.4 1.9.7a7 7 0 0 1 2-1.2l.3-2h4l.3 2a7 7 0 0 1 2 1.2l1.9-.7 2 3.4-1.6 1.2a7 7 0 0 1 0 2.4z",
        "workspace" to "M12 19a7 7 0 1 0 0-14 7 7 0 0 0 0 14z",
        "extensions" to "M19.5 11H18V7.5A1.5 1.5 0 0 0 16.5 6H13V4.5a2 2 0 0 0-4 0V6H5.5A1.5 1.5 0 0 0 4 7.5V11h1.5a2 2 0 0 1 0 4H4v3.5A1.5 1.5 0 0 0 5.5 20H9v-1.5a2 2 0 0 1 4 0V20h3.5a1.5 1.5 0 0 0 1.5-1.5V15h1.5a2 2 0 0 0 0-4z",
        "chevron" to "M10 7l5 5-5 5",
        "group" to "M5 5h14v14H5zM12 9v6M9 12h6",
        "update" to "M12 4v11M7.5 10.5L12 15l4.5-4.5M5 19h14",
        "link" to "M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1",
        "copy" to "M9 9h10v10H9zM5 15V5h10",
        "paste" to "M9 5.5H6V20h12V5.5h-3M9 4h6v3.5H9z",
        "action" to "M13.5 3 6 13.5h6L10.5 21 18 10.5h-6z",
        "edit" to "M5 19l1-4L15.5 5.5a2.1 2.1 0 0 1 3 3L9 18zM13.5 7.5l3 3",
        "tab" to "M4 6h16v13H4zM4 10h16",
        // The Background panel's, the web panel's 16-unit ones at 1.5x (ui/backgroundPanel.js).
        "none" to "M16.5 7.5 7.5 16.5",
        "undo" to "M9 5.25 4.5 9.75l4.5 4.5M4.5 9.75h9.75a5.25 5.25 0 0 1 0 10.5H10.5",
        "shuffle" to "M3 6.75h3.75l9 10.5H21M3 17.25h3.75l2.4 -2.85M13.35 9.6l2.4 -2.85H21M18 3.75l3 3 -3 3M18 14.25l3 3 -3 3",
        "image" to "M4 5h16v14H4zM4 16l5-5 4 4 2-2 5 5M15.5 9.5h.01",
        "download" to "M12 4v11M7.5 10.5L12 15l4.5-4.5M5 19h14",
        // A site reaching the local network or this device: the web shells' 16-unit glyph at 1.5x.
        "network" to "M12 7.875a2.625 2.625 0 1 0 0-5.25 2.625 2.625 0 0 0 0 5.25zM5.25 21.375a2.625 2.625 0 1 0 0-5.25 2.625 2.625 0 0 0 0 5.25zM18.75 21.375a2.625 2.625 0 1 0 0-5.25 2.625 2.625 0 0 0 0 5.25zM10.83 7.59L6.42 16.41M13.17 7.59l4.41 8.82M7.875 18.75h8.25",
        // What else a site asks for, the web shells' glyphs at 1.5x too.
        "camera" to "M4.875 6h9a2.25 2.25 0 0 1 2.25 2.25v7.5a2.25 2.25 0 0 1-2.25 2.25h-9a2.25 2.25 0 0 1-2.25-2.25v-7.5A2.25 2.25 0 0 1 4.875 6zM16.125 10.5L21.375 7.5v9l-5.25-3",
        "microphone" to "M12 2.625A3.375 3.375 0 0 1 15.375 6v5.25a3.375 3.375 0 0 1-6.75 0V6A3.375 3.375 0 0 1 12 2.625zM5.25 11.25a6.75 6.75 0 0 0 13.5 0M12 18v3.375",
        "location" to "M12 21.375c4.5-4.8 6.75-8.4 6.75-11.25a6.75 6.75 0 0 0-13.5 0c0 2.85 2.25 6.45 6.75 11.25zM12 12.375a2.25 2.25 0 1 0 0-4.5 2.25 2.25 0 0 0 0 4.5z",
        "bell" to "M6 17.25V10.5a6 6 0 0 1 12 0v6.75l1.5 1.5H4.5zM9.75 21h4.5",
        "file" to "M7 3.5h6.5L18 8v12.5H7zM13.5 3.5V8H18",
        "pause" to "M9 6.5v11M15 6.5v11",
        // A tab's sound, and none: the web shells' (ui/soundPaths.js) on this box.
        "sound" to "M3.75 9.45h3.45L12 5.25v13.5l-4.8-4.2H3.75zM15.45 9.3a3.9 3.9 0 0 1 0 5.4M18 6.75a7.5 7.5 0 0 1 0 10.5",
        "muted" to "M3.75 9.45h3.45L12 5.25v13.5l-4.8-4.2H3.75zM3.75 3.75l16.5 16.5",
        "up" to "M6 15l6-6 6 6",
        "down" to "M6 9l6 6 6-6",
        "find" to "M10.5 17a6.5 6.5 0 1 0 0-13 6.5 6.5 0 0 0 0 13zM15.5 15.5L20 20",
        "play" to "M8 6l10 6-10 6z",
        // A download's Cancel, a square as stop is (a cross is Remove), and its Retry.
        "square" to "M7 7h10v10H7z",
        "retry" to "M19 12a7 7 0 1 1-2.05-4.95M19 4.5V8h-3.5",
        "star" to "M12 4l2.4 5 5.4.6-4 3.7 1.1 5.3L12 16l-4.9 2.6 1.1-5.3-4-3.7 5.4-.6z",
        "share" to "M18 7.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM6 14.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM18 21.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5zM8.2 10.8l7.6-4.4M8.2 13.2l7.6 4.4",
        "text" to "M5 6h14M5 12h14M5 18h9",
        "desktop" to "M3.5 5h17v11h-17zM9 20h6M12 16v4",
        "print" to "M7 9V4h10v5M7 17H5v-7h14v7h-2M7 14h10v6H7z",
        // The switcher's two views, and the choice made in a sheet of choices.
        "grid" to "M5 5h5.5v5.5H5zM13.5 5H19v5.5h-5.5zM5 13.5h5.5V19H5zM13.5 13.5H19V19h-5.5z",
        "list" to "M5 7h14M5 12h14M5 17h14",
        "check" to "M5 12.5l4.5 4.5L19 7.5",
        // The QR scanner's (docs/passkeys.md): the way in, its torch off and on, and the kinds of code.
        "external" to "M10 6H5v13h13v-5M13 5h6v6M19 5l-8 8",
        "qr" to "M4 9V5a1 1 0 0 1 1-1h4M15 4h4a1 1 0 0 1 1 1v4M20 15v4a1 1 0 0 1-1 1h-4M9 20H5a1 1 0 0 1-1-1v-4M8 8h3v3H8zM14 8h2v2h-2zM8 14h2v2H8zM14 14h2v2h-2z",
        "torch" to "M8 4h8v4l-2 3v9h-4v-9L8 8z",
        "torchOn" to "M8 8h8v2l-2 3v8h-4v-8L8 10zM12 2.5v2.5M6 3.5l1.5 1.8M18 3.5l-1.5 1.800",
        "passkey" to "M8 16a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM12 12h9M18 12v3M15 12v2",
        "wifi" to "M4 10c5-4.500 11-4.500 16 0M7 13.500c3-2.700 7-2.700 10 0M10 17c1.200-1 2.800-1 4 0",
        "phone" to "M8.5 4H5.500a1.500 1.500 0 0 0-1.500 1.600C4.600 13.500 10.500 19.400 18.400 20a1.500 1.500 0 0 0 1.600-1.500v-3l-4-1.500-1.500 2c-2.500-1-5-3.500-6-6l2-1.500z",
        "outside" to "M13 5h6v6M19 5l-8 8M17 14v4a1 1 0 0 1-1 1H6a1 1 0 0 1-1-1V8a1 1 0 0 1 1-1h4",
        "folder" to "M3.5 7a1.5 1.5 0 0 1 1.5-1.5h4.5l2 2H19a1.5 1.5 0 0 1 1.5 1.5v8.5A1.5 1.5 0 0 1 19 19H5a1.5 1.5 0 0 1-1.5-1.5z",
    )

    private val parsed = HashMap<String, Path>()

    private val stroke = Paint(Paint.ANTI_ALIAS_FLAG).apply {
        style = Paint.Style.STROKE
        strokeCap = Paint.Cap.ROUND
        strokeJoin = Paint.Join.ROUND
    }
    private val dots = Paint(Paint.ANTI_ALIAS_FLAG)

    /**
     * Draws icon name in color, size px square, centred on cx, cy. "more" is ⋮ and "dots" ⋯, as on the web.
     * Filled, the shape is filled with the colour too, as a star that is on. weight is the
     * stroke's, on the 24-unit box.
     */
    fun draw(canvas: Canvas, name: String, color: Int, size: Float, cx: Float, cy: Float, filled: Boolean = false, weight: Float = 1.5f) {
        val scale = size / 24f
        canvas.save()
        canvas.translate(cx - size / 2, cy - size / 2)
        canvas.scale(scale, scale)
        if (name == "more") {
            dots.color = color
            for (y in listOf(6f, 12f, 18f)) canvas.drawCircle(12f, y, 1.6f, dots)
        } else if (name == "dots") {
            dots.color = color
            for (x in listOf(6f, 12f, 18f)) canvas.drawCircle(x, 12f, 1.6f, dots)
        } else {
            val path = parsed.getOrPut(name) { parse(paths.getValue(name)) }
            if (filled) {
                dots.color = color
                canvas.drawPath(path, dots)
            }
            stroke.color = color
            stroke.strokeWidth = weight
            canvas.drawPath(path, stroke)
        }
        canvas.restore()
    }

    /** An SVG path's data as an Android Path: M L H V C S A Z, absolute and relative. */
    fun parse(d: String): Path {
        val path = Path()
        val tokens = Regex("""[MmLlHhVvCcSsAaZz]|-?(?:\d+\.?\d*|\.\d+)(?:e-?\d+)?""").findAll(d).map { it.value }.toList()
        var i = 0
        var cmd = 'M'
        var x = 0f
        var y = 0f
        var startX = 0f
        var startY = 0f
        var lastCx = 0f
        var lastCy = 0f
        fun num() = tokens[i++].toFloat()
        while (i < tokens.size) {
            if (tokens[i][0].isLetter()) cmd = tokens[i++][0]
            val rel = cmd.isLowerCase()
            val ox = if (rel) x else 0f
            val oy = if (rel) y else 0f
            when (cmd.uppercaseChar()) {
                'M' -> {
                    x = ox + num(); y = oy + num()
                    path.moveTo(x, y)
                    startX = x; startY = y
                    // Pairs after a move are lines.
                    cmd = if (rel) 'l' else 'L'
                }
                'L' -> { x = ox + num(); y = oy + num(); path.lineTo(x, y) }
                'H' -> { x = ox + num(); path.lineTo(x, y) }
                'V' -> { y = oy + num(); path.lineTo(x, y) }
                'C' -> {
                    val x1 = ox + num(); val y1 = oy + num()
                    lastCx = ox + num(); lastCy = oy + num()
                    x = ox + num(); y = oy + num()
                    path.cubicTo(x1, y1, lastCx, lastCy, x, y)
                }
                'S' -> {
                    val x1 = 2 * x - lastCx; val y1 = 2 * y - lastCy
                    lastCx = ox + num(); lastCy = oy + num()
                    x = ox + num(); y = oy + num()
                    path.cubicTo(x1, y1, lastCx, lastCy, x, y)
                }
                'A' -> {
                    val rx = num(); val ry = num(); val rot = num()
                    val large = num() != 0f; val sweep = num() != 0f
                    val x2 = ox + num(); val y2 = oy + num()
                    arc(path, x, y, rx, ry, rot, large, sweep, x2, y2)
                    x = x2; y = y2
                }
                'Z' -> { path.close(); x = startX; y = startY }
            }
        }
        return path
    }

    // An SVG arc from x1, y1 to x2, y2, by its centre (SVG 1.1, appendix F.6.5). The icons'
    // arcs are circles, so the rotation is ignored.
    @Suppress("UNUSED_PARAMETER")
    private fun arc(path: Path, x1: Float, y1: Float, rxIn: Float, ryIn: Float, rot: Float,
                    large: Boolean, sweep: Boolean, x2: Float, y2: Float) {
        if (x1 == x2 && y1 == y2) return
        var rx = abs(rxIn).toDouble()
        var ry = abs(ryIn).toDouble()
        val dx = (x1 - x2) / 2.0
        val dy = (y1 - y2) / 2.0
        val lambda = (dx * dx) / (rx * rx) + (dy * dy) / (ry * ry)
        if (lambda > 1) { rx *= sqrt(lambda); ry *= sqrt(lambda) }
        val num = rx * rx * ry * ry - rx * rx * dy * dy - ry * ry * dx * dx
        val den = rx * rx * dy * dy + ry * ry * dx * dx
        var coef = sqrt(maxOf(0.0, num / den))
        if (large == sweep) coef = -coef
        val cxp = coef * rx * dy / ry
        val cyp = -coef * ry * dx / rx
        val cx = cxp + (x1 + x2) / 2.0
        val cy = cyp + (y1 + y2) / 2.0
        fun angle(ux: Double, uy: Double, vx: Double, vy: Double): Double {
            val dot = ux * vx + uy * vy
            val len = sqrt(ux * ux + uy * uy) * sqrt(vx * vx + vy * vy)
            var a = acos((dot / len).coerceIn(-1.0, 1.0))
            if (ux * vy - uy * vx < 0) a = -a
            return a
        }
        val start = angle(1.0, 0.0, (dx - cxp) / rx, (dy - cyp) / ry)
        var delta = angle((dx - cxp) / rx, (dy - cyp) / ry, (-dx - cxp) / rx, (-dy - cyp) / ry)
        if (!sweep && delta > 0) delta -= 2 * PI
        if (sweep && delta < 0) delta += 2 * PI
        val oval = RectF((cx - rx).toFloat(), (cy - ry).toFloat(), (cx + rx).toFloat(), (cy + ry).toFloat())
        val deg = 180 / PI
        // arcTo with a full circle draws nothing: split it.
        if (abs(delta) >= 2 * PI - 1e-6) {
            path.arcTo(oval, (start * deg).toFloat(), (delta / 2 * deg).toFloat())
            path.arcTo(oval, ((start + delta / 2) * deg).toFloat(), (delta / 2 * deg).toFloat())
        } else {
            path.arcTo(oval, (start * deg).toFloat(), (delta * deg).toFloat())
        }
        // The arc ends exactly where SVG says, whatever the float error.
        path.lineTo(x2, y2)
    }
}
