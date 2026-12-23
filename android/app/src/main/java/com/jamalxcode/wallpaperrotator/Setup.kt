package com.jamalxcode.wallpaperrotator

import android.app.WallpaperManager
import android.appwidget.AppWidgetManager
import android.content.ComponentName
import android.content.Context
import android.os.PowerManager

/** What's left to set up. Each step is checked on the phone, so doing it any other way counts too. */
enum class Step(val title: String, val about: String, val action: String) {
    WALLPAPER(
        "Set the live wallpaper",
        "Pictures then change by themselves, and each screen gets its own crop. Choose the home and lock screens if your phone offers both.",
        "Set as live wallpaper",
    ),
    WIDGET(
        "Add the info box",
        "The time, weather, your links and the markets on the home screen. Make it larger to see more.",
        "Add the widget",
    ),
    BATTERY(
        "Keep the pictures changing",
        "Samsung puts apps it thinks are unused to sleep, which stops the changes. Allow this app to run in the background.",
        "Allow",
    );

    fun done(c: Context): Boolean = when (this) {
        WALLPAPER -> WallpaperManager.getInstance(c).wallpaperInfo?.packageName == c.packageName
        WIDGET -> AppWidgetManager.getInstance(c).getAppWidgetIds(ComponentName(c, InfoWidget::class.java)).isNotEmpty()
        BATTERY -> c.getSystemService(PowerManager::class.java).isIgnoringBatteryOptimizations(c.packageName)
    }

    private val key get() = "skipped_$name"
    fun skip() = Rotator.prefs.edit().putBoolean(key, true).apply()

    companion object {
        /** The next step that's neither done nor put off; null when there's none. */
        fun next(c: Context): Step? = entries.firstOrNull { !it.done(c) && !Rotator.prefs.getBoolean(it.key, false) }
    }
}
