package com.jamalxcode.wallpaperrotator

import android.appwidget.AppWidgetManager
import android.content.BroadcastReceiver
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.service.quicksettings.TileService
import androidx.work.Constraints
import androidx.work.ExistingPeriodicWorkPolicy
import androidx.work.ExistingWorkPolicy
import androidx.work.NetworkType
import androidx.work.OneTimeWorkRequest
import androidx.work.OutOfQuotaPolicy
import androidx.work.PeriodicWorkRequest
import androidx.work.WorkManager
import androidx.work.Worker
import androidx.work.WorkerParameters
import com.jamalxcode.wallpaperrotator.core.Core
import java.util.concurrent.TimeUnit

/** When pictures change and figures refresh. Android runs these, batched to save battery. */
object Schedule {
    val INTERVALS = listOf(15 to "15 minutes", 30 to "30 minutes", 60 to "Hour", 180 to "3 hours", 360 to "6 hours", 1440 to "Day")

    fun apply(c: Context, replace: Boolean = false) {
        val p = Rotator.prefs
        val wm = WorkManager.getInstance(c)
        if (p.getBoolean("paused", false)) {
            wm.cancelUniqueWork("rotate")
        } else {
            val net = if (p.getBoolean("wifiOnly", true)) NetworkType.UNMETERED else NetworkType.CONNECTED
            val every = p.getInt("minutes", 60).toLong()
            wm.enqueueUniquePeriodicWork(
                "rotate", if (replace) ExistingPeriodicWorkPolicy.UPDATE else ExistingPeriodicWorkPolicy.KEEP,
                PeriodicWorkRequest.Builder(RotateWorker::class.java, every, TimeUnit.MINUTES)
                    .setInitialDelay(every, TimeUnit.MINUTES)
                    .setConstraints(Constraints.Builder().setRequiredNetworkType(net).setRequiresBatteryNotLow(true).build()).build(),
            )
        }
        val widgets = AppWidgetManager.getInstance(c).getAppWidgetIds(ComponentName(c, InfoWidget::class.java))
        if (widgets.isEmpty()) wm.cancelUniqueWork("info") else wm.enqueueUniquePeriodicWork(
            "info", ExistingPeriodicWorkPolicy.KEEP,
            PeriodicWorkRequest.Builder(InfoWorker::class.java, 30, TimeUnit.MINUTES)
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build()).build(),
        )
    }

    /** A new picture now, on any connection: the user asked for it. */
    fun next(c: Context) = once(c, "next", RotateWorker::class.java)

    fun refresh(c: Context) = once(c, "refresh", InfoWorker::class.java)

    private fun once(c: Context, name: String, w: Class<out Worker>) {
        WorkManager.getInstance(c).enqueueUniqueWork(
            name, ExistingWorkPolicy.KEEP,
            OneTimeWorkRequest.Builder(w)
                .setConstraints(Constraints.Builder().setRequiredNetworkType(NetworkType.CONNECTED).build())
                .setExpedited(OutOfQuotaPolicy.RUN_AS_NON_EXPEDITED_WORK_REQUEST).build(),
        )
    }
}

class RotateWorker(c: Context, p: WorkerParameters) : Worker(c, p) {
    override fun doWork(): Result {
        Rotator.next() // on failure, the next turn tries again
        return Result.success()
    }
}

class InfoWorker(c: Context, p: WorkerParameters) : Worker(c, p) {
    override fun doWork(): Result {
        Rotator.start()
        Core.refreshInfo()
        InfoWidget.update(applicationContext)
        return Result.success()
    }
}

/** The widget's Next and Refresh buttons. */
class ActionReceiver : BroadcastReceiver() {
    override fun onReceive(c: Context, i: Intent) {
        when (i.action) {
            NEXT -> Schedule.next(c)
            REFRESH -> Schedule.refresh(c)
        }
    }

    companion object {
        const val NEXT = "com.jamalxcode.wallpaperrotator.NEXT"
        const val REFRESH = "com.jamalxcode.wallpaperrotator.REFRESH"
    }
}

/** "Next wallpaper" in Quick Settings, in place of the desktop's keyboard shortcut. */
class NextTile : TileService() {
    override fun onClick() = Schedule.next(this)
}
