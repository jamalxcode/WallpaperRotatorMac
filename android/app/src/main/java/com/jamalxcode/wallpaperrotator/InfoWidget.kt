package com.jamalxcode.wallpaperrotator

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.net.Uri
import android.os.Bundle
import android.provider.AlarmClock
import android.provider.CalendarContract
import android.text.format.DateFormat
import android.util.Log
import android.util.SizeF
import android.view.View
import android.widget.RemoteViews
import com.jamalxcode.wallpaperrotator.core.Core
import org.json.JSONArray
import org.json.JSONObject
import java.util.Locale
import kotlin.math.abs

/**
 * The desktop info box as a home screen widget. Android picks the layout for the
 * space it has: only the links, a compact box, a tall one for the cover screen,
 * or the whole box on the inner screen.
 */
class InfoWidget : AppWidgetProvider() {
    override fun onUpdate(c: Context, m: AppWidgetManager, ids: IntArray) {
        Schedule.apply(c)
        Schedule.refresh(c)
        val pending = goAsync()
        update(c) { pending.finish() }
    }

    override fun onDisabled(c: Context) = Schedule.apply(c)

    override fun onAppWidgetOptionsChanged(c: Context, m: AppWidgetManager, id: Int, o: Bundle) {
        val pending = goAsync()
        update(c) { pending.finish() }
    }

    companion object {
        val LINKS = listOf(
            Triple(R.id.video, "📺", "https://video.sala.company/"),
            Triple(R.id.radio, "📻", "https://radio.sala.company/"),
            Triple(R.id.heat, "🔥", "https://heat.sala.company/"),
            Triple(R.id.reader, "📖", "https://reader.sala.company/"),
            Triple(R.id.news, "📰", "https://news.sala.company/"),
        )
        private val WEATHER = mapOf(
            "sun.max" to "☀️", "moon.stars" to "🌙", "moon" to "🌙", "cloud.sun" to "⛅", "cloud.moon" to "☁️",
            "cloud" to "☁️", "cloud.fog" to "🌫️", "cloud.drizzle" to "🌦️", "cloud.heavyrain" to "🌧️", "cloud.rain" to "🌧️",
            "cloud.snow" to "🌨️", "cloud.sun.rain" to "🌦️", "cloud.moon.rain" to "🌧️", "cloud.bolt.rain" to "⛈️",
            "sun.haze" to "🌫️", "moon.haze" to "🌫️",
        )
        private const val UP = 0xFF6BA8FF.toInt()
        private const val DOWN = 0xFFF5B34A.toInt()

        data class Size(val w: Float, val h: Float, val layout: Int, val narrow: Boolean)

        val SIZES = listOf(
            Size(215f, 56f, R.layout.widget_links, true),
            Size(230f, 114f, R.layout.widget_compact, true),
            Size(320f, 114f, R.layout.widget_compact, false),
            Size(290f, 242f, R.layout.widget_medium, true),
            Size(290f, 480f, R.layout.widget_tall, true),
            Size(520f, 430f, R.layout.widget_full, true),
            Size(660f, 430f, R.layout.widget_full, false),
        )

        fun update(context: Context, done: () -> Unit = {}) {
            val c = context.applicationContext
            Rotator.background.execute {
                try {
                    val m = AppWidgetManager.getInstance(c)
                    val ids = m.getAppWidgetIds(ComponentName(c, InfoWidget::class.java))
                    if (ids.isNotEmpty()) m.updateAppWidget(ids, build(c))
                } catch (e: Throwable) {
                    Log.w(Rotator.TAG, "widget: $e")
                } finally {
                    done()
                }
            }
        }

        fun build(c: Context): RemoteViews {
            Rotator.start()
            val info = JSONObject(Core.info())
            val pic = Rotator.current()
            val art = WidgetArt(c)
            return RemoteViews(
                mapOf(
                    // The layouts, by the smallest size each one fits.
                    *SIZES.map { (w, h, id, narrow) -> SizeF(w, h) to layout(c, id, info, pic, art, narrow) }.toTypedArray()
                )
            )
        }

        internal fun layout(c: Context, id: Int, info: JSONObject, pic: Picture?, art: WidgetArt, narrow: Boolean): RemoteViews {
            val v = RemoteViews(c.packageName, id)
            for ((view, emoji, url) in LINKS) {
                v.setImageViewBitmap(view, art.glowing(emoji))
                v.setOnClickPendingIntent(view, open(c, url))
            }
            if (id == R.layout.widget_links) return v

            // The date in the phone's own order, with the city in front if there's room.
            val pattern = DateFormat.getBestDateTimePattern(Locale.getDefault(), if (id == R.layout.widget_full && !narrow) "EEEdMMMyyyy" else "EEEdMMM")
            val city = info.optString("city").replace("'", "''")
            val date = if (id == R.layout.widget_compact && narrow || city.isEmpty()) pattern else "'$city · '$pattern"
            v.setCharSequence(R.id.date, "setFormat12Hour", date)
            v.setCharSequence(R.id.date, "setFormat24Hour", date)
            v.setOnClickPendingIntent(R.id.clock, activity(c, Intent(AlarmClock.ACTION_SHOW_ALARMS)))

            val icon = WEATHER[info.optString("icon")] ?: ""
            v.setTextViewText(R.id.temp, listOf(icon, info.optString("temp")).filter { it.isNotEmpty() }.joinToString(" "))
            v.setTextViewText(R.id.range, info.optString("range").let { if (narrow) it.substringBefore(" · ") else it })
            v.setOnClickPendingIntent(R.id.weather, weather(c))
            v.setOnClickPendingIntent(R.id.next, action(c, ActionReceiver.NEXT))
            v.setOnClickPendingIntent(R.id.refresh, action(c, ActionReceiver.REFRESH))
            v.setInt(R.id.next, "setImageAlpha", if (Rotator.busy) 90 else 255)
            if (id == R.layout.widget_compact) {
                val show = if (narrow) View.GONE else View.VISIBLE
                v.setViewVisibility(R.id.next, show)
                v.setViewVisibility(R.id.refresh, show)
                return v
            }

            v.setOnClickPendingIntent(R.id.clocks, activity(c, Intent(AlarmClock.ACTION_SHOW_ALARMS)))
            v.setOnClickPendingIntent(R.id.picture, activity(c, Intent(c, MainActivity::class.java)))
            v.setTextViewText(
                R.id.picture,
                if (Rotator.busy) "Finding a new picture…"
                else if (Rotator.update().isNotEmpty()) "⬆ Version ${Rotator.update()} is ready: tap to get it"
                else pic?.let { p -> listOf(p.title, p.credit, p.source).filter { it.isNotBlank() }.distinct().joinToString(" · ") } ?: "",
            )
            if (id == R.layout.widget_medium) return v

            // Refreshed only every half hour, so no countdown that would go stale.
            val open = info.optString("status").startsWith("US market open ")
            v.setTextViewText(R.id.status, if (open) "US market open" else "US market closed")
            val updated = info.optString("updated")
            v.setTextViewText(R.id.updated, listOf(if (updated.isEmpty()) "" else "Prices $updated", if (narrow) "" else "heat.sala.company").filter { it.isNotEmpty() }.joinToString(" · "))
            v.setOnClickPendingIntent(R.id.updated, open(c, "https://heat.sala.company/"))
            markets(c, v, info.optJSONArray("markets") ?: JSONArray(), art)
            if (id == R.layout.widget_full) {
                v.setImageViewBitmap(R.id.calendar, art.months(if (narrow) 1 else 2))
                v.setOnClickPendingIntent(
                    R.id.calendar,
                    activity(c, Intent(Intent.ACTION_VIEW, CalendarContract.CONTENT_URI.buildUpon().appendPath("time").build())),
                )
            }
            return v
        }

        private fun markets(c: Context, v: RemoteViews, list: JSONArray, art: WidgetArt) {
            v.removeAllViews(R.id.markets)
            for (i in 0 until list.length()) {
                val m = list.getJSONObject(i)
                val r = RemoteViews(c.packageName, R.layout.row_market)
                val chg = m.optDouble("chg")
                val color = if (chg >= 0) UP else DOWN
                r.setInt(R.id.row, "setBackgroundResource", if (i % 2 == 0) R.drawable.row_dark else R.drawable.row_light)
                r.setTextViewText(R.id.sym, m.optString("sym"))
                if (m.optBoolean("ok")) {
                    r.setTextViewText(R.id.price, m.optString("price"))
                    r.setTextViewText(R.id.chg, (if (chg >= 0) "▲ " else "▼ ") + change(chg, m.optBoolean("yield")))
                    r.setTextColor(R.id.chg, color)
                    art.spark(m.optJSONArray("spark"), color)?.let { r.setImageViewBitmap(R.id.spark, it) }
                } else {
                    r.setTextViewText(R.id.price, "—")
                }
                m.optString("chart").takeIf { it.isNotEmpty() }?.let { r.setOnClickPendingIntent(R.id.row, open(c, it)) }
                v.addView(R.id.markets, r)
            }
        }

        fun change(chg: Double, yield: Boolean): String {
            val sign = if (chg < 0) "−" else "+"
            return if (yield) sign + String.format(Locale.ROOT, "%.0f bp", abs(chg) * 100)
            else sign + String.format(Locale.ROOT, "%.2f%%", abs(chg))
        }

        fun open(c: Context, url: String) = activity(c, Intent(Intent.ACTION_VIEW, Uri.parse(url)))

        private fun activity(c: Context, i: Intent): PendingIntent =
            PendingIntent.getActivity(c, 0, i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)

        private fun action(c: Context, a: String): PendingIntent =
            PendingIntent.getBroadcast(c, 0, Intent(c, ActionReceiver::class.java).setAction(a), PendingIntent.FLAG_IMMUTABLE)

        /** The phone's weather app if it has one, else a forecast in the browser. */
        private fun weather(c: Context): PendingIntent {
            for (p in listOf("com.sec.android.daemonapp", "com.google.android.apps.weather")) {
                c.packageManager.getLaunchIntentForPackage(p)?.let { return activity(c, it) }
            }
            return open(c, "https://www.google.com/search?q=weather")
        }
    }
}
