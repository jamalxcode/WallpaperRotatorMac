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

    enum class Way { FILL, MATTE, WHOLE }

    /** The share of the picture left when it fills the screen. */
    fun kept(pw: Int, ph: Int, w: Int, h: Int): Float {
        val s = max(w.toFloat() / pw, h.toFloat() / ph)
        return (w / s) * (h / s) / (pw.toFloat() * ph)
    }

    fun choose(frame: String, pw: Int, ph: Int, w: Int, h: Int): Way = when {
        frame == "whole" -> Way.WHOLE // round Earth views, on black
        frame == "matte" && kept(pw, ph, w, h) < 0.6f -> Way.MATTE // don't cut a painting in half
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
                val x = (tw - cw) / 2
                val y = (th - h) / 2
                return ImageDecoder.decodeBitmap(ImageDecoder.createSource(file)) { d, _, _ ->
                    d.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
                    d.setTargetSize(tw, th)
                    d.crop = Rect(x, y, x + cw, y + h)
                }
            }
            Way.WHOLE, Way.MATTE -> {
                val whole = frame == "whole"
                val s = min(w.toFloat() / pw, h.toFloat() / ph) * if (whole) 0.94f else 1f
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
                val l = (w - tw) / 2f
                val t = (h - th) / 2f
                c.drawBitmap(pic, null, RectF(l, t, l + tw, t + th), smooth)
                return out
            }
        }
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
