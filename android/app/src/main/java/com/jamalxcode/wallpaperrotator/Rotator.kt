package com.jamalxcode.wallpaperrotator

import android.annotation.SuppressLint
import android.content.Context
import android.content.SharedPreferences
import android.os.Handler
import android.os.Looper
import android.text.format.DateFormat
import android.util.Log
import androidx.core.text.util.LocalePreferences
import com.jamalxcode.wallpaperrotator.core.Core
import org.json.JSONObject
import java.util.TimeZone
import java.util.concurrent.CopyOnWriteArraySet
import java.util.concurrent.Executors

/** The picture on screen. [frame] is how to fit it: "fill", "matte" or "whole". */
data class Picture(
    val path: String, val title: String, val credit: String, val source: String,
    val page: String, val description: String, val frame: String,
)

/** The app's one door to the shared Go core. */
@SuppressLint("StaticFieldLeak") // the application context
object Rotator {
    const val TAG = "WallpaperRotator"
    private lateinit var app: Context
    private var started = false
    private val main = Handler(Looper.getMainLooper())
    private val listeners = CopyOnWriteArraySet<() -> Unit>()

    /** Quick background work (decoding, reading state); downloads run in WorkManager. */
    val background = Executors.newSingleThreadExecutor()

    val prefs: SharedPreferences get() = app.getSharedPreferences("settings", Context.MODE_PRIVATE)

    @Volatile var busy = false
        private set

    /** Why the last change failed, or "". */
    @Volatile var problem = ""
        private set

    fun init(context: Context) { app = context.applicationContext }

    /** Opens the core. Not on the main thread: it reads the history from disk. */
    @Synchronized
    fun start() {
        if (!started) {
            Core.start(app.filesDir.path, app.cacheDir.path, PhoneHost(app))
            started = true
        }
        val f = LocalePreferences.getTemperatureUnit() == LocalePreferences.TemperatureUnit.FAHRENHEIT
        Core.setRegion(TimeZone.getDefault().id, f, DateFormat.is24HourFormat(app))
    }

    fun current(): Picture? {
        start()
        val s = Core.current()
        if (s.isEmpty()) return null
        val j = JSONObject(s)
        return Picture(
            j.getString("path"), j.optString("title"), j.optString("credit"), j.optString("source"),
            j.optString("page_url"), j.optString("description"), j.optString("frame"),
        )
    }

    /** Finds a new picture; blocks for up to a few minutes. */
    fun next(): Boolean {
        start()
        busy = true
        changed()
        try {
            Core.next()
            problem = ""
            return true
        } catch (e: Exception) {
            Log.w(TAG, "next: ${e.message}")
            problem = e.message ?: "Couldn't fetch a picture"
            return false
        } finally {
            busy = false
            changed()
        }
    }

    fun previous() = background.execute {
        start()
        if (Core.previous()) changed()
    }

    fun onChange(l: () -> Unit) { listeners += l }
    fun removeOnChange(l: () -> Unit) { listeners -= l }

    /** Tells the wallpaper, the widget and the window that something changed. */
    fun changed() {
        main.post { listeners.forEach { it() } }
        InfoWidget.update(app)
    }
}
