package com.jamalxcode.wallpaperrotator

import android.app.WallpaperColors
import android.graphics.Bitmap
import android.graphics.Canvas
import android.graphics.Color
import android.graphics.LinearGradient
import android.graphics.Paint
import android.graphics.RectF
import android.graphics.Shader
import android.os.Handler
import android.os.Looper
import android.service.wallpaper.WallpaperService
import android.util.Log
import android.view.SurfaceHolder
import kotlin.math.max

/**
 * Shows the current picture, framed for whichever screen it's on. It draws only
 * when something changes (a new picture, folding or unfolding, a page scroll),
 * so it costs no battery while it just sits there.
 */
class RotatorWallpaper : WallpaperService() {
    override fun onCreateEngine(): Engine = PictureEngine()

    private inner class PictureEngine : Engine() {
        private val main = Handler(Looper.getMainLooper())
        private val paint = Paint(Paint.FILTER_BITMAP_FLAG)
        private var width = 0
        private var height = 0
        private var shown: Bitmap? = null
        private var shownFor = "" // path and size [shown] was made for
        private var offset = 0.5f
        private var pans = false // this launcher reports page scrolling
        private val listener = { load(false) }

        override fun onCreate(holder: SurfaceHolder) {
            super.onCreate(holder)
            setOffsetNotificationsEnabled(true)
            Rotator.onChange(listener)
            if (!isPreview) Schedule.apply(this@RotatorWallpaper)
        }

        override fun onDestroy() {
            Rotator.removeOnChange(listener)
            shown = null
            super.onDestroy()
        }

        override fun onSurfaceChanged(holder: SurfaceHolder, format: Int, w: Int, h: Int) {
            super.onSurfaceChanged(holder, format, w, h)
            width = w
            height = h
            draw() // the old picture at once, so folding never flashes black
            load()
        }

        override fun onSurfaceRedrawNeeded(holder: SurfaceHolder) = draw()

        override fun onVisibilityChanged(visible: Boolean) {
            if (visible) load()
        }

        override fun onOffsetsChanged(x: Float, y: Float, xStep: Float, yStep: Float, xPx: Int, yPx: Int) {
            val now = xStep > 0f && xStep < 1f
            if (now != pans) {
                pans = now
                load()
            }
            val o = if (now) x.coerceIn(0f, 1f) else 0.5f
            if (o != offset) {
                offset = o
                draw()
            }
        }

        /** ask: fetch a first picture if there is none. Not after a failed try, or it would loop. */
        private fun load(ask: Boolean = true) {
            val w = width
            val h = height
            val pan = pans
            if (w <= 0 || h <= 0) return
            Rotator.background.execute {
                val p = try { Rotator.current() } catch (e: Throwable) { null }
                if (p == null) {
                    if (ask && !Rotator.busy) Schedule.next(this@RotatorWallpaper)
                    return@execute
                }
                val key = "${p.path} $w $h $pan"
                if (key == shownFor) return@execute
                val b = try {
                    Framing.render(p.path, p.frame, w, h, pan)
                } catch (e: Throwable) {
                    Log.w(Rotator.TAG, "drawing ${p.path}: $e")
                    return@execute
                }
                main.post {
                    if (w != width || h != height) return@post // folded meanwhile
                    val first = !shownFor.startsWith(p.path)
                    shown = b
                    shownFor = key
                    draw()
                    if (first) notifyColorsChanged()
                }
            }
        }

        override fun onComputeColors(): WallpaperColors? = shown?.let {
            WallpaperColors.fromBitmap(Bitmap.createScaledBitmap(it, 96, max(1, 96 * it.height / it.width), true))
        }

        private fun draw() {
            val holder = surfaceHolder
            if (width <= 0 || !holder.surface.isValid) return
            var c: Canvas? = null
            try {
                c = holder.lockHardwareCanvas() ?: return
                val b = shown
                if (b == null) waiting(c) else {
                    val s = max(width.toFloat() / b.width, height.toFloat() / b.height)
                    val bw = b.width * s
                    val bh = b.height * s
                    val l = -(bw - width) * offset
                    val t = -(bh - height) / 2
                    c.drawBitmap(b, null, RectF(l, t, l + bw, t + bh), paint)
                }
            } catch (e: Exception) {
                Log.w(Rotator.TAG, "draw: $e")
            } finally {
                if (c != null) try { holder.unlockCanvasAndPost(c) } catch (_: Exception) { }
            }
        }

        private fun waiting(c: Canvas) {
            val p = Paint(Paint.ANTI_ALIAS_FLAG)
            p.shader = LinearGradient(0f, height.toFloat(), width.toFloat(), 0f, Color.rgb(11, 16, 38), Color.rgb(123, 79, 163), Shader.TileMode.CLAMP)
            c.drawPaint(p)
            p.shader = null
            p.color = Color.WHITE
            p.textAlign = Paint.Align.CENTER
            p.textSize = 16 * resources.displayMetrics.density
            c.drawText("Finding your first picture…", width / 2f, height / 2f, p)
        }
    }
}
