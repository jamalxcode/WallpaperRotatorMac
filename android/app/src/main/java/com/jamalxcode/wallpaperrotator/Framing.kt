package com.jamalxcode.wallpaperrotator

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.ImageDecoder
import android.graphics.Paint
import android.graphics.Rect
import android.graphics.RectF
import java.io.File
import kotlin.math.abs
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/**
 * Fits a picture to a screen of any shape. A folding phone has a tall, narrow
 * cover screen and a nearly square inner one, so each gets its own crop.
 */
object Framing {
    /** How far a wide picture may reach past a narrow screen, to pan as home pages scroll. */
    private const val PAN = 1.5f

    /** The share of a painting that always stays in view. */
    const val MATTE_KEEPS = 0.67f

    enum class Way { FILL, MATTE, WHOLE }

    /** The share of the picture left when it fills the screen. */
    fun kept(pw: Int, ph: Int, w: Int, h: Int): Float {
        val s = max(w.toFloat() / pw, h.toFloat() / ph)
        return (w / s) * (h / s) / (pw.toFloat() * ph)
    }

    fun choose(frame: String, pw: Int, ph: Int, w: Int, h: Int): Way = when {
        frame == "whole" -> Way.WHOLE // round Earth views, on black
        frame == "matte" && kept(pw, ph, w, h) < 0.55f -> Way.MATTE // don't cut a painting in half
        else -> Way.FILL
    }

    /** The picture drawn for a w × h screen; wider than w when it can pan. */
    fun render(path: String, frame: String, w: Int, h: Int, pan: Boolean): Bitmap {
        val o = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(path, o)
        require(o.outWidth > 0) { "can't read $path" }
        val pw = o.outWidth
        val ph = o.outHeight
        val file = File(path)
        when (choose(frame, pw, ph, w, h)) {
            Way.FILL -> {
                val s = max(w.toFloat() / pw, h.toFloat() / ph)
                val tw = max(w, (pw * s).roundToInt())
                val th = max(h, (ph * s).roundToInt())
                val cw = if (pan) min(tw, (w * PAN).toInt()) else w
                val (fx, fy) = focus(file, w / (pw * s), h / (ph * s))
                val x = (fx * tw - cw / 2f).roundToInt().coerceIn(0, tw - cw)
                val y = (fy * th - h / 2f).roundToInt().coerceIn(0, th - h)
                return ImageDecoder.decodeBitmap(ImageDecoder.createSource(file)) { d, _, _ ->
                    d.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
                    d.setTargetSize(tw, th)
                    d.crop = Rect(x, y, x + cw, y + h)
                }
            }
            Way.WHOLE, Way.MATTE -> {
                val whole = frame == "whole"
                val fit = min(w.toFloat() / pw, h.toFloat() / ph)
                // A painting may lose a third of itself, so it isn't a small band on a tall screen.
                val s = if (whole) fit * 0.94f else min(fit / MATTE_KEEPS, max(w.toFloat() / pw, h.toFloat() / ph))
                val tw = max(1, (pw * s).roundToInt())
                val th = max(1, (ph * s).roundToInt())
                val pic = PhoneHost.decode(file, max(tw, th))
                val out = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
                val c = Canvas(out)
                val smooth = Paint(Paint.FILTER_BITMAP_FLAG or Paint.ANTI_ALIAS_FLAG)
                c.drawColor(Color.BLACK)
                if (!whole) {
                    c.drawBitmap(blurred(pic, w, h), null, Rect(0, 0, w, h), smooth)
                    c.drawColor(Color.argb(115, 0, 0, 0))
                }
                val (fx, fy) = if (whole) 0.5f to 0.5f else focus(file, min(1f, w.toFloat() / tw), min(1f, h.toFloat() / th))
                val l = if (tw <= w) (w - tw) / 2f else (w / 2f - fx * tw).coerceIn((w - tw).toFloat(), 0f)
                val t = if (th <= h) (h - th) / 2f else (h / 2f - fy * th).coerceIn((h - th).toFloat(), 0f)
                c.drawBitmap(pic, null, RectF(l, t, l + tw, t + th), smooth)
                return out
            }
        }
    }

    /**
     * Where to centre a crop that keeps [keepX] × [keepY] of the picture (each 0 to
     * 1), so that it holds the subject. What stands out is what differs from the
     * picture's average colour and from its own surroundings; the middle wins ties.
     */
    fun focus(file: File, keepX: Float, keepY: Float): Pair<Float, Float> {
        if (keepX > 0.97f && keepY > 0.97f) return 0.5f to 0.5f
        val b = PhoneHost.decode(file, 96)
        val w = b.width
        val h = b.height
        val px = IntArray(w * h)
        b.getPixels(px, 0, w, 0, 0, w, h)
        b.recycle()
        return focus(px, w, h, keepX, keepY)
    }

    fun focus(px: IntArray, w: Int, h: Int, keepX: Float, keepY: Float): Pair<Float, Float> {
        val n = w * h
        val ch = Array(3) { k -> FloatArray(n) { (px[it] shr (16 - 8 * k) and 255).toFloat() } }
        val out = FloatArray(n)
        for (c in ch) {
            val mean = c.average().toFloat()
            for (y in 0 until h) for (x in 0 until w) {
                val i = y * w + x
                val dx = c[i] - c[if (x + 1 < w) i + 1 else i]
                val dy = c[i] - c[if (y + 1 < h) i + w else i]
                out[i] += abs(c[i] - mean) + 2 * (abs(dx) + abs(dy))
            }
        }
        // Only what clearly stands out counts, or a large sky would outweigh a bird.
        val typical = out.average().toFloat()
        val cols = FloatArray(w)
        val rows = FloatArray(h)
        for (y in 0 until h) for (x in 0 until w) {
            val v = max(0f, out[y * w + x] - 1.3f * typical)
            cols[x] += v
            rows[y] += v
        }
        return best(cols, keepX) to best(rows, keepY)
    }

    /** The centre (0 to 1) of the stretch of [v], [keep] long, that holds the most. */
    private fun best(v: FloatArray, keep: Float): Float {
        val n = (v.size * keep).roundToInt().coerceIn(1, v.size)
        val total = v.sum()
        if (n == v.size || total <= 0f) return 0.5f
        var top = -1f
        var at = 0.5f
        for (i in 0..v.size - n) {
            var sum = 0f
            for (k in i until i + n) sum += v[k]
            val centre = (i + n / 2f) / v.size
            val score = sum / total - 0.55f * abs(centre - 0.5f)
            if (score > top) { top = score; at = centre }
        }
        return at
    }

    /** A soft copy filling w × h: shrunk to a few pixels and stretched back in two steps. */
    private fun blurred(src: Bitmap, w: Int, h: Int): Bitmap {
        val s = max(w.toFloat() / src.width, h.toFloat() / src.height)
        val cw = min(src.width, (w / s).roundToInt())
        val ch = min(src.height, (h / s).roundToInt())
        val crop = Bitmap.createBitmap(src, (src.width - cw) / 2, (src.height - ch) / 2, cw, ch)
        // Halving repeatedly averages every pixel, so no single bright one shows as a blotch.
        var b = crop
        while (min(b.width, b.height) > 24) b = Bitmap.createScaledBitmap(b, max(1, b.width / 2), max(1, b.height / 2), true)
        while (min(b.width, b.height) < 200) b = Bitmap.createScaledBitmap(b, b.width * 2, b.height * 2, true)
        return b
    }
}
