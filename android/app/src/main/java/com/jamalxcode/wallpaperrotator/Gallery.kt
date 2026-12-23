package com.jamalxcode.wallpaperrotator

import android.content.ContentValues
import android.content.Context
import android.graphics.BitmapFactory
import android.os.Environment
import android.provider.MediaStore
import java.io.File
import java.io.IOException

/** Copies a picture to the phone's gallery, where it stays until the user deletes it. */
object Gallery {
    private val FOLDER = Environment.DIRECTORY_PICTURES + "/Wallpaper Rotator/"
    private val STORE = MediaStore.Images.Media.EXTERNAL_CONTENT_URI

    /** False if this picture was saved before. Not on the main thread. */
    fun save(c: Context, p: Picture): Boolean {
        val o = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeFile(p.path, o)
        val mime = o.outMimeType ?: throw IOException("can't read the picture")
        // The file's own number in the name keeps two pictures called "Sunset" apart.
        val id = File(p.path).name.substringBefore('-')
        val title = p.title.replace(Regex("[^\\p{L}\\p{N} ,.()'-]+"), " ").trim().take(80).trim('.', ' ').ifEmpty { "Wallpaper" }
        val name = "$title $id." + if (mime == "image/png") "png" else "jpg"
        val r = c.contentResolver
        r.query(
            STORE, arrayOf(MediaStore.Images.Media._ID),
            "${MediaStore.Images.Media.DISPLAY_NAME}=? AND ${MediaStore.Images.Media.RELATIVE_PATH}=?", arrayOf(name, FOLDER), null,
        )?.use { if (it.count > 0) return false }
        val v = ContentValues().apply {
            put(MediaStore.Images.Media.DISPLAY_NAME, name)
            put(MediaStore.Images.Media.MIME_TYPE, mime)
            put(MediaStore.Images.Media.RELATIVE_PATH, FOLDER)
            put(MediaStore.Images.Media.IS_PENDING, 1)
        }
        val uri = r.insert(STORE, v) ?: throw IOException("the gallery refused it")
        try {
            (r.openOutputStream(uri) ?: throw IOException("can't write to the gallery")).use { out -> File(p.path).inputStream().use { it.copyTo(out) } }
            r.update(uri, ContentValues().apply { put(MediaStore.Images.Media.IS_PENDING, 0) }, null, null)
        } catch (e: Exception) {
            r.delete(uri, null, null) // no half-written picture left behind
            throw e
        }
        return true
    }
}
