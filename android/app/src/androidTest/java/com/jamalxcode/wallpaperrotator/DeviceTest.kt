package com.jamalxcode.wallpaperrotator

import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Canvas
import android.graphics.Color
import android.util.Log
import android.view.View
import android.view.View.MeasureSpec
import android.view.ViewGroup
import android.widget.FrameLayout
import android.widget.TextView
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import com.jamalxcode.wallpaperrotator.core.Core
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import java.net.URLEncoder

/** Run on a phone or emulator: ./gradlew connectedDebugAndroidTest */
@RunWith(AndroidJUnit4::class)
class DeviceTest {
    private val app: Context = InstrumentationRegistry.getInstrumentation().targetContext
    private val out = File(app.getExternalFilesDir(null), "snapshots").apply { mkdirs() }

    private fun save(b: Bitmap, name: String) = File(out, "$name.png").outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 100, it) }

    private fun picture(w: Int, h: Int): File = File(app.cacheDir, "test-$w-$h.png").also { f ->
        val b = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
        b.eraseColor(Color.rgb(40, 90, 160))
        f.outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 100, it) }
    }

    /** The Fold 7's cover and inner screens, and its inner screen turned sideways. */
    private val screens = listOf(1080 to 2520, 1968 to 2184, 2184 to 1968)

    @Test fun picturesFitEveryScreen() {
        for ((pw, ph) in listOf(3000 to 2000, 2000 to 3000, 1500 to 1500, 6000 to 1000)) {
            val f = picture(pw, ph)
            for ((w, h) in screens) for (frame in listOf("fill", "matte", "whole")) for (pan in listOf(false, true)) {
                val b = Framing.render(f.path, frame, w, h, pan)
                assertEquals("$pw×$ph $frame on $w×$h", h, b.height)
                assertTrue(b.width >= w && b.width <= w * 1.5f + 1 && (pan || b.width == w))
            }
        }
    }

    /** A bright spot off to one side ends up on screen, not cut away. */
    @Test fun cropsKeepTheSubject() {
        for ((sx, sy) in listOf(0.12f to 0.5f, 0.85f to 0.4f, 0.5f to 0.5f)) {
            val b = Bitmap.createBitmap(3000, 2000, Bitmap.Config.ARGB_8888)
            val c = Canvas(b)
            c.drawColor(Color.rgb(60, 90, 70))
            c.drawCircle(3000 * sx, 2000 * sy, 170f, android.graphics.Paint().apply { color = Color.rgb(250, 200, 40) })
            val f = File(app.cacheDir, "test-subject.png")
            f.outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 100, it) }
            for (pan in listOf(false, true)) {
                val r = Framing.render(f.path, "fill", 1080, 2520, pan)
                val left = (r.width - 1080) / 2
                val seen = (0 until r.width step 6).filter { Color.red(r.getPixel(it, (2520 * sy).toInt())) > 200 }
                assertTrue("subject at $sx, pan $pan", seen.isNotEmpty() && seen.last() - seen.first() > 380)
                if (!pan) assertTrue(seen.first() >= left && seen.last() <= left + 1080)
            }
        }
    }

    /** A square painting on the cover screen: larger than its full width would allow, not cut by more than a third. */
    @Test fun paintingsFillMostOfTheCover() {
        val f = File(app.cacheDir, "test-art.png")
        val b = Bitmap.createBitmap(1500, 1500, Bitmap.Config.ARGB_8888)
        b.eraseColor(Color.rgb(200, 180, 90))
        f.outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 100, it) }
        val r = Framing.render(f.path, "matte", 1080, 2520, false)
        val rows = (0 until 2520).count { Color.red(r.getPixel(540, it)) > 190 } // the blurred copy is darker
        assertEquals(1080 / Framing.MATTE_KEEPS, rows.toFloat(), 4f)
    }

    @Test fun savesToTheGalleryOnce() {
        val f = File(app.cacheDir, "${System.nanoTime()}-test.jpg")
        picture(1500, 1500).copyTo(f, true)
        val p = Picture(f.path, "Test: a/b “picture”", "", "", "", "", "fill")
        assertTrue(Gallery.save(app, p))
        assertTrue(!Gallery.save(app, p))
        val n = app.contentResolver.delete(
            android.provider.MediaStore.Images.Media.EXTERNAL_CONTENT_URI,
            "${android.provider.MediaStore.Images.Media.DISPLAY_NAME} LIKE ?", arrayOf("Test%${f.name.substringBefore('-')}%"),
        )
        assertEquals(1, n)
        f.delete()
    }

    /** Middle and subject crops side by side, for looking at: pictures in files/look. */
    @Test fun cropSheet() {
        val files = File(app.filesDir, "look").listFiles()?.sorted()?.take(24) ?: return
        val sheet = Bitmap.createBitmap(8 * 300, 3 * 330, Bitmap.Config.ARGB_8888)
        val c = Canvas(sheet)
        files.forEachIndexed { i, f ->
            val x = i % 8 * 300f
            val y = i / 8 * 330f
            val p = PhoneHost.decode(f, 290)
            c.drawBitmap(p, x, y, null)
            val keep = minOf(1f, 1080f / 2520 * p.height / p.width)
            val at = Framing.focus(f, keep, 1f).first
            val half = p.width * keep / 2
            val line = android.graphics.Paint().apply { style = android.graphics.Paint.Style.STROKE; strokeWidth = 3f; color = Color.WHITE }
            c.drawRect(x + p.width / 2 - half, y + 2, x + p.width / 2 + half, y + p.height - 2, line)
            line.color = Color.RED
            c.drawRect(x + p.width * at - half, y, x + p.width * at + half, y + p.height.toFloat(), line)
        }
        save(sheet, "crops")
    }

    @Test fun picturesAreStoredAtScreenSize() {
        for ((pw, ph) in listOf(6000 to 4000, 3000 to 4000, 1920 to 1280)) {
            val f = picture(pw, ph)
            PhoneHost(app).fit(f.path)
            val o = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            BitmapFactory.decodeFile(f.path, o)
            val h = minOf(ph, PhoneHost.MAX_HEIGHT)
            assertEquals("$pw×$ph", h, o.outHeight)
            assertEquals("$pw×$ph", pw * h / ph.toFloat(), o.outWidth.toFloat(), 1f)
        }
    }

    @Test fun paintingsAreNotCutInHalf() {
        assertEquals(Framing.Way.MATTE, Framing.choose("matte", 3000, 2000, 1080, 2520))
        assertEquals(Framing.Way.FILL, Framing.choose("matte", 2000, 2200, 1968, 2184))
        assertEquals(Framing.Way.FILL, Framing.choose("fill", 3000, 2000, 1080, 2520))
        assertEquals(Framing.Way.WHOLE, Framing.choose("whole", 1500, 1500, 1968, 2184))
    }

    @Test fun widgetFitsItsSizes() {
        Rotator.start()
        Core.refreshInfo()
        val info = JSONObject(Core.info())
        val pic = Picture("", "Chrysanthemums", "Pierre-Auguste Renoir", "Art Institute of Chicago", "", "", "matte")
        val d = app.resources.displayMetrics.density
        val art = WidgetArt(app)
        val ins = InstrumentationRegistry.getInstrumentation()
        val window = ins.startActivitySync(Intent(app, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
        val cut = ArrayList<String>()
        for (s in InfoWidget.SIZES) ins.runOnMainSync {
            val name = "widget-${s.w.toInt()}x${s.h.toInt()}"
            val host = FrameLayout(app)
            window.addContentView(host, ViewGroup.LayoutParams(1, 1)) // clocks only run in a window
            host.addView(InfoWidget.layout(app, s.layout, info, pic, art, s.narrow).apply(app, host))
            val w = (s.w * d).toInt()
            val h = (s.h * d).toInt()
            host.measure(MeasureSpec.makeMeasureSpec(w, MeasureSpec.EXACTLY), MeasureSpec.makeMeasureSpec(h, MeasureSpec.EXACTLY))
            host.layout(0, 0, w, h)
            val b = Bitmap.createBitmap(w, h, Bitmap.Config.ARGB_8888)
            val c = Canvas(b)
            c.drawColor(Color.rgb(70, 95, 120))
            host.draw(c)
            save(b, name)
            clipped(host.getChildAt(0), name, cut)
            (host.parent as ViewGroup).removeView(host)
        }
        window.finish()
        assertTrue(cut.joinToString("\n"), cut.isEmpty())
    }

    /** Lists the views that stick out of their box, and text too tall for its own. */
    private fun clipped(v: View, name: String, cut: MutableList<String>) {
        if (v.visibility != View.VISIBLE) return
        if (v is TextView && v.text.isNotEmpty() && v.layout != null && v.layout.height > v.height + 2)
            cut += "$name: \"${v.text}\" needs ${v.layout.height} px, has ${v.height}"
        // The picture's title may be shortened; times and prices may not.
        if (v is TextView && v.id != R.id.picture && v.layout != null && v.layout.getEllipsisCount(0) > 0) cut += "$name: \"${v.text}\" is shortened"
        if (v is ViewGroup) for (i in 0 until v.childCount) {
            val k = v.getChildAt(i)
            if (k.visibility == View.VISIBLE && (k.right > v.width || k.bottom > v.height || k.top < 0))
                cut += "$name: ${k.javaClass.simpleName} ${(k as? TextView)?.text ?: k.contentDescription ?: ""} ends at ${k.right},${k.bottom} in ${v.width}×${v.height}"
            clipped(k, name, cut)
        }
    }

    /** Pictures from Commons, read into memory only. */
    private fun commons(search: String, n: Int): List<Pair<String, Bitmap>> {
        fun get(u: String) = (URL(u).openConnection() as HttpURLConnection).run {
            setRequestProperty("User-Agent", "WallpaperRotator-test/1.0 (https://github.com/jamalxcode/WallpaperRotatorMac)")
            inputStream.use { it.readBytes() }
        }
        val q = URLEncoder.encode("$search filetype:bitmap", "UTF-8")
        var reply = ""
        for (i in 1..5) { // "Search is currently too busy" is common
            reply = String(get("https://commons.wikimedia.org/w/api.php?action=query&format=json&generator=search&gsrnamespace=6&gsrlimit=$n&gsrsearch=$q&prop=imageinfo&iiprop=url&iiurlwidth=960"))
            if ("\"error\"" !in reply) break
            Thread.sleep(4000)
        }
        val pages = JSONObject(reply).optJSONObject("query")?.getJSONObject("pages") ?: error("Commons said: ${reply.take(400)}")
        return pages.keys().asSequence().mapNotNull { k ->
            val p = pages.getJSONObject(k)
            val b = get(p.getJSONArray("imageinfo").getJSONObject(0).getString("thumburl"))
            Thread.sleep(300)
            BitmapFactory.decodeByteArray(b, 0, b.size)?.let { p.getString("title") to it }
        }.toList()
    }

    @Test fun peopleAreNoticed() {
        val portraits = commons("astronaut portrait", 8)
        assertTrue("no pictures found", portraits.size >= 5)
        val found = portraits.count { (t, b) -> PhoneHost.look(b).also { Log.i("LookTest", "portrait $t: $it") }.people >= 0.12f }
        assertTrue("noticed $found of ${portraits.size} portraits", found >= portraits.size * 3 / 4)
        val beach = commons("swimsuit", 8)
        for ((t, b) in beach) Log.i("LookTest", "beach $t: ${PhoneHost.look(b)}")
    }

    /** Pictures the Mac version already accepted, if any were copied to files/look. */
    @Test fun landscapesPass() {
        val files = File(app.filesDir, "look").listFiles() ?: return
        var wrong = 0
        for (f in files) {
            val r = PhoneHost.look(PhoneHost.decode(f, 1024))
            val no = r.people >= 0.12f || r.swimwear >= 0.3f || r.skull >= 0.5f
            if (no) wrong++
            Log.i("LookTest", "${if (no) "REJECTED" else "ok"} ${f.name}: $r")
        }
        Log.i("LookTest", "rejected $wrong of ${files.size}")
        assertTrue("rejected $wrong of ${files.size}", wrong <= files.size / 5)
    }
}
