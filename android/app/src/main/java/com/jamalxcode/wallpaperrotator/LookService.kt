package com.jamalxcode.wallpaperrotator

import android.app.Service
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.ServiceConnection
import android.os.Binder
import android.os.IBinder
import android.os.Parcel
import android.os.Process
import android.util.Log
import com.google.mlkit.common.MlKit
import java.util.concurrent.CompletableFuture
import java.util.concurrent.TimeUnit

/**
 * Runs the people check in a process of its own that ends with each change: the
 * models take over 100 MB, which the wallpaper would otherwise hold on to.
 */
class LookService : Service() {
    private val binder = object : Binder() {
        override fun onTransact(code: Int, data: Parcel, reply: Parcel?, flags: Int): Boolean {
            if (code != LOOK) return super.onTransact(code, data, reply, flags)
            reply?.writeString(PhoneHost.lookAt(data.readString() ?: ""))
            return true
        }
    }

    override fun onCreate() {
        super.onCreate()
        MlKit.initialize(this) // its own start-up only covers the main process
    }

    override fun onBind(i: Intent): IBinder = binder

    override fun onDestroy() {
        super.onDestroy()
        Process.killProcess(Process.myPid())
    }

    companion object { const val LOOK = IBinder.FIRST_CALL_TRANSACTION }
}

/** The app's side of [LookService]: starts it when first needed, ends it with [close]. */
class Looker(private val context: Context) {
    private var link: ServiceConnection? = null
    private var service = CompletableFuture<IBinder>()

    @Synchronized
    fun look(path: String): String {
        for (attempt in 1..2) { // Android may end the process at any time: start it once more
            val data = Parcel.obtain()
            val reply = Parcel.obtain()
            try {
                if (link == null) open()
                val b = service.get(20, TimeUnit.SECONDS)
                data.writeString(path)
                if (b.transact(LookService.LOOK, data, reply, 0)) return reply.readString() ?: ""
            } catch (e: Exception) {
                Log.w(Rotator.TAG, "picture check, attempt $attempt: $e")
            } finally {
                data.recycle(); reply.recycle()
            }
            close()
        }
        return ""
    }

    private fun open() {
        val f = CompletableFuture<IBinder>()
        service = f
        val l = object : ServiceConnection {
            override fun onServiceConnected(n: ComponentName, b: IBinder) { f.complete(b) }
            override fun onServiceDisconnected(n: ComponentName) {}
        }
        link = l
        context.bindService(Intent(context, LookService::class.java), l, Context.BIND_AUTO_CREATE)
    }

    @Synchronized
    fun close() {
        link?.let { try { context.unbindService(it) } catch (_: IllegalArgumentException) { } }
        link = null
    }
}
