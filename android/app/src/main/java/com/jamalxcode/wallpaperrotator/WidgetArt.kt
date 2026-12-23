package com.jamalxcode.wallpaperrotator

import android.content.Context
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.DashPathEffect
import android.graphics.Paint
import android.graphics.Path
import android.graphics.RectF
import android.graphics.Typeface
import org.json.JSONArray
import java.time.LocalDate
import java.time.format.TextStyle
import java.util.Locale

/** The widget's small drawings: glowing emoji, day charts and the calendar. */
class WidgetArt(c: Context) {
    private val d = c.resources.displayMetrics.density.coerceAtMost(3f)
    private val emoji = HashMap<String, Bitmap>()
    private val calendars = HashMap<Int, Bitmap>()

    /** An emoji with a soft white glow in its own shape, so it reads as a button. */
    fun glowing(e: String): Bitmap = emoji.getOrPut(e) {
        val size = (64 * d).toInt()
        val p = Paint(Paint.ANTI_ALIAS_FLAG).apply { textSize = size * 0.62f; textAlign = Paint.Align.CENTER }
        val plain = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val y = size / 2f - (p.ascent() + p.descent()) / 2
        Canvas(plain).drawText(e, size / 2f, y, p)
        val out = Bitmap.createBitmap(size, size, Bitmap.Config.ARGB_8888)
        val blur = Paint().apply { maskFilter = android.graphics.BlurMaskFilter(size * 0.075f, android.graphics.BlurMaskFilter.Blur.NORMAL) }
        val at = IntArray(2)
        val shape = plain.extractAlpha(blur, at)
        val white = Paint().apply { color = Color.WHITE }
        val canvas = Canvas(out)
        repeat(2) { canvas.drawBitmap(shape, at[0].toFloat(), at[1].toFloat(), white) }
        canvas.drawBitmap(plain, 0f, 0f, null)
        out
    }

    fun spark(a: JSONArray?, color: Int): Bitmap? {
        if (a == null || a.length() < 2) return null
        val v = FloatArray(a.length()) { a.optDouble(it).toFloat() }
        val lo = v.min()
        val hi = v.max()
        val w = 56 * d
        val h = 17 * d
        val b = Bitmap.createBitmap(w.toInt(), h.toInt(), Bitmap.Config.ARGB_8888)
        val c = Canvas(b)
        val p = Paint(Paint.ANTI_ALIAS_FLAG)
        val box = RectF(d / 2, d / 2, w - d / 2, h - d / 2)
        p.color = 0x40000000
        c.drawRoundRect(box, 3 * d, 3 * d, p)
        p.style = Paint.Style.STROKE
        p.strokeWidth = d * 0.7f
        p.color = 0x59FFFFFF
        c.drawRoundRect(box, 3 * d, 3 * d, p)
        val path = Path()
        for (i in v.indices) {
            val x = 4 * d + (w - 8 * d) * i / (v.size - 1)
            val f = if (hi > lo) (v[i] - lo) / (hi - lo) else 0.5f
            val y = h - 3.5f * d - (h - 7 * d) * f
            if (i == 0) path.moveTo(x, y) else path.lineTo(x, y)
        }
        p.color = color
        p.strokeWidth = 1.5f * d
        p.strokeJoin = Paint.Join.ROUND
        c.drawPath(path, p)
        return b
    }

    /** This month, or this and next side by side, on a dotted grid, with today marked. */
    fun months(n: Int, today: LocalDate = LocalDate.now()): Bitmap = calendars.getOrPut(n) {
        val gap = 14 * d
        val mw = 158 * d
        val w = n * mw + (n - 1) * gap
        val b = Bitmap.createBitmap(w.toInt(), (190 * d).toInt(), Bitmap.Config.ARGB_8888)
        val c = Canvas(b)
        for (i in 0 until n) month(c, today.withDayOfMonth(1).plusMonths(i.toLong()), today, i * (mw + gap), mw)
        b
    }

    private fun month(c: Canvas, first: LocalDate, today: LocalDate, x: Float, w: Float) {
        val p = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = Color.WHITE; setShadowLayer(3 * d, 0f, d * 0.6f, 0xE6000000.toInt()) }
        val cell = w / 7
        val row = 24 * d
        val top = 22 * d
        p.typeface = Typeface.create("sans-serif-medium", Typeface.NORMAL)
        p.textSize = 11 * d
        p.letterSpacing = 0.04f
        c.drawText("${first.month.getDisplayName(TextStyle.FULL, Locale.ENGLISH).uppercase()} ${first.year}", x, 12 * d, p)
        p.letterSpacing = 0f
        p.textAlign = Paint.Align.CENTER
        p.textSize = 10.5f * d
        val dots = Paint().apply { color = 0x73FFFFFF; strokeWidth = d * 0.8f; pathEffect = DashPathEffect(floatArrayOf(d, 2 * d), 0f) }
        val lead = first.dayOfWeek.value % 7 // weeks start on Sunday
        val rows = (lead + first.lengthOfMonth() + 6) / 7
        fun put(s: String, col: Int, r: Int) =
            c.drawText(s, x + cell * (col + 0.5f), top + row * (r + 0.5f) - (p.ascent() + p.descent()) / 2, p)
        "SMTWTFS".forEachIndexed { i, ch -> put(ch.toString(), i, 0) }
        for (r in 1..rows) c.drawLine(x, top + row * r, x + w, top + row * r, dots)
        for (k in 1..6) c.drawLine(x + cell * k, top, x + cell * k, top + row * (rows + 1), dots)
        for (day in 1..first.lengthOfMonth()) {
            val i = lead + day - 1
            val now = first.withDayOfMonth(day) == today
            if (now) {
                val box = Paint(Paint.ANTI_ALIAS_FLAG).apply { color = 0xF24D80C7.toInt() }
                val l = x + cell * (i % 7)
                val t = top + row * (i / 7 + 1)
                c.drawRoundRect(RectF(l + d, t + 2 * d, l + cell - d, t + row - 2 * d), 5 * d, 5 * d, box)
            }
            p.isFakeBoldText = now
            put(day.toString(), i % 7, i / 7 + 1)
        }
    }
}
