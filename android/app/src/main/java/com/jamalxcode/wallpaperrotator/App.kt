package com.jamalxcode.wallpaperrotator

import android.app.Application

class App : Application() {
    override fun onCreate() {
        super.onCreate()
        Rotator.init(this)
    }
}
