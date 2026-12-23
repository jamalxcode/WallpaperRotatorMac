package com.jamalxcode.wallpaperrotator

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.ImageDecoder
import android.util.Log
import com.google.android.gms.tasks.Tasks
import com.google.mlkit.vision.common.InputImage
import com.google.mlkit.vision.face.FaceDetection
import com.google.mlkit.vision.face.FaceDetectorOptions
import com.google.mlkit.vision.label.ImageLabeling
import com.google.mlkit.vision.label.defaults.ImageLabelerOptions
import com.google.mlkit.vision.segmentation.Segmentation
import com.google.mlkit.vision.segmentation.selfie.SelfieSegmenterOptions
import com.jamalxcode.wallpaperrotator.core.Host
import java.io.File
import java.util.Locale
import java.util.concurrent.TimeUnit
import kotlin.math.max
import kotlin.math.min
import kotlin.math.roundToInt

/** What the Go core asks the phone to do: decode pictures and look for people in them. */
class PhoneHost(context: Context) : Host {
    private val looker = Looker(context)

    /** Ends the picture-checking process; call after each change. */
    fun done() = looker.close()

    override fun shrink(path: String, out: String, maxPx: Long): Boolean = try {
        val b = decode(File(path), maxPx.toInt())
        File(out).outputStream().use { b.compress(Bitmap.CompressFormat.PNG, 100, it) }
        b.recycle()
        true
    } catch (e: Throwable) { // a damaged file, or too big for memory
        Log.w(Rotator.TAG, "shrink: $e")
        false
    }

    /** Stores a new picture no taller than the screens need: the tall cover screen wants the most. */
    override fun fit(path: String) {
        try {
            val o = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            BitmapFactory.decodeFile(path, o)
            if (o.outWidth <= 0 || (o.outHeight <= MAX_HEIGHT && File(path).length() < MAX_BYTES)) return
            val scale = min(1.0, MAX_HEIGHT.toDouble() / o.outHeight)
            val b = decode(File(path), (max(o.outWidth, o.outHeight) * scale).roundToInt())
            val tmp = File("$path.fit")
            tmp.outputStream().use { b.compress(Bitmap.CompressFormat.JPEG, 88, it) }
            b.recycle()
            if (tmp.length() >= File(path).length() || !tmp.renameTo(File(path))) tmp.delete()
        } catch (e: Throwable) {
            Log.w(Rotator.TAG, "fit: $e")
        }
    }

    override fun look(path: String): String = looker.look(path)

    data class Seen(val people: Float, val swimwear: Float, val skull: Float, val notes: String)

    companion object {
        const val MAX_HEIGHT = 2520 // the Fold's cover screen; its inner one is 2,184
        const val MAX_BYTES = 2_500_000L

        fun decode(f: File, maxPx: Int): Bitmap =
            ImageDecoder.decodeBitmap(ImageDecoder.createSource(f)) { d, info, _ ->
                d.allocator = ImageDecoder.ALLOCATOR_SOFTWARE
                val long = max(info.size.width, info.size.height)
                if (long > maxPx) d.setTargetSize(
                    max(1, (info.size.width.toLong() * maxPx / long).toInt()),
                    max(1, (info.size.height.toLong() * maxPx / long).toInt()),
                )
            }

        /** The check's numbers for the Go core, "" if it failed. */
        fun lookAt(path: String): String = try {
            val r = look(decode(File(path), 1024))
            String.format(Locale.ROOT, "%.3f %.3f %.3f", r.people, r.swimwear, r.skull)
        } catch (e: Throwable) {
            Log.w(Rotator.TAG, "look: $e")
            ""
        }

        /** Everything runs on the phone; the models are part of the app. */
        fun look(b: Bitmap): Seen {
            val img = InputImage.fromBitmap(b, 0)
            val labeler = ImageLabeling.getClient(ImageLabelerOptions.Builder().setConfidenceThreshold(0.3f).build())
            val faces = FaceDetection.getClient(FaceDetectorOptions.Builder().setMinFaceSize(0.05f).build())
            val people = Segmentation.getClient(
                SelfieSegmenterOptions.Builder().setDetectorMode(SelfieSegmenterOptions.SINGLE_IMAGE_MODE).build()
            )
            try {
                val labels = Tasks.await(labeler.process(img), 30, TimeUnit.SECONDS).associate { it.text to it.confidence }
                val found = Tasks.await(faces.process(img), 30, TimeUnit.SECONDS)
                val mask = Tasks.await(people.process(img), 30, TimeUnit.SECONDS)
                val buf = mask.buffer.asFloatBuffer()
                val n = mask.width * mask.height
                var on = 0
                for (i in 0 until n) if (buf.get(i) > 0.8f) on++
                val area = on.toFloat() / max(1, n)
                val hint = labels.filterKeys { it in PERSON_LABELS }.values.maxOrNull() ?: 0f
                // A body is about 7 times its face; the mask alone also lights up on
                // statues and rocks, so it only counts with a face or a person-like label.
                val faceArea = found.sumOf { it.boundingBox.width() * it.boundingBox.height() } * 7f / (b.width * b.height)
                val human = if (found.isNotEmpty() || hint > 0.5f) max(area, min(1f, faceArea)) else 0f
                return Seen(
                    human,
                    labels["Swimwear"] ?: 0f,
                    0f, // this model has no label for skulls; the title filters still catch them
                    "mask %.2f faces %d %s".format(Locale.ROOT, area, found.size, labels),
                )
            } finally {
                labeler.close(); faces.close(); people.close()
            }
        }

        private val PERSON_LABELS = setOf(
            "Person", "Selfie", "Skin", "Flesh", "Muscle", "Hair", "Smile", "Beard", "Moustache", "Lipstick", "Eyelash",
            "Hand", "Dress", "Swimwear", "Bikini", "Model", "Crowd", "Team", "Bride", "Baby", "Fun", "Dance", "Jacket", "Jeans",
        )
    }
}
