package com.jamalxcode.wallpaperrotator

import android.annotation.SuppressLint
import android.app.Activity
import android.app.AlertDialog
import android.app.WallpaperManager
import android.appwidget.AppWidgetManager
import android.content.ActivityNotFoundException
import android.content.ComponentName
import android.content.Intent
import android.graphics.Bitmap
import android.net.Uri
import android.os.Bundle
import android.provider.Settings
import android.text.InputType
import android.util.Log
import android.util.TypedValue
import android.view.Gravity
import android.view.View
import android.view.ViewGroup.LayoutParams.MATCH_PARENT
import android.view.ViewGroup.LayoutParams.WRAP_CONTENT
import android.view.WindowInsets
import android.widget.AdapterView
import android.widget.ArrayAdapter
import android.widget.Button
import android.widget.EditText
import android.widget.ImageView
import android.widget.LinearLayout
import android.widget.PopupMenu
import android.widget.ScrollView
import android.widget.SeekBar
import android.widget.Spinner
import android.widget.Switch
import android.widget.TextView
import android.widget.Toast
import com.jamalxcode.wallpaperrotator.core.Core
import org.json.JSONArray
import java.io.File
import kotlin.concurrent.thread

/** Now showing and the settings: one column on the cover screen, two on the inner one. */
class MainActivity : Activity() {
    private lateinit var image: ImageView
    private lateinit var title: TextView
    private lateinit var credit: TextView
    private lateinit var about: TextView
    private lateinit var health: TextView
    private lateinit var next: Button
    private lateinit var actions: View
    private lateinit var setup: LinearLayout
    private lateinit var update: Button
    private var shownPath = ""
    private var page = ""
    private val listener = { show() }

    override fun onCreate(state: Bundle?) {
        super.onCreate(state)
        val wide = resources.configuration.screenWidthDp >= 600
        val showing = column()
        val settings = column()
        nowShowing(showing)
        settings(settings)
        val root = LinearLayout(this).apply { orientation = if (wide) LinearLayout.HORIZONTAL else LinearLayout.VERTICAL }
        if (wide) {
            root.addView(scroll(showing), LinearLayout.LayoutParams(0, MATCH_PARENT, 1f))
            root.addView(scroll(settings), LinearLayout.LayoutParams(0, MATCH_PARENT, 1f))
        } else {
            val both = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL }
            both.addView(showing)
            both.addView(settings)
            root.addView(scroll(both), LinearLayout.LayoutParams(MATCH_PARENT, MATCH_PARENT))
        }
        root.setOnApplyWindowInsetsListener { v, i ->
            val b = i.getInsets(WindowInsets.Type.systemBars() or WindowInsets.Type.displayCutout() or WindowInsets.Type.ime())
            v.setPadding(b.left, b.top, b.right, b.bottom)
            WindowInsets.CONSUMED
        }
        setContentView(root)
    }

    override fun onStart() {
        super.onStart()
        Rotator.onChange(listener)
        show()
        thread { Rotator.start(); Rotator.checkForUpdate() } // may wait on the network: not on Rotator.background
    }

    override fun onResume() {
        super.onResume()
        showSetup() // a step may have been done outside the app
    }

    override fun onStop() {
        Rotator.removeOnChange(listener)
        super.onStop()
    }

    // ---- now showing

    private fun nowShowing(c: LinearLayout) {
        setup = column().apply {
            setPadding(dp(18), dp(14), dp(18), dp(14))
            background = getDrawable(R.drawable.card)
        }
        c.addView(setup, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT).apply { bottomMargin = dp(16) })
        update = button("") { open(Core.downloadURL(Rotator.update())) }.apply { visibility = View.GONE }
        c.addView(row(update))
        image = ImageView(this).apply {
            adjustViewBounds = true
            maxHeight = dp(420)
            clipToOutline = true
            background = getDrawable(R.drawable.panel)
            contentDescription = "The current wallpaper"
        }
        c.addView(image, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT))
        title = text("", 22f).apply { setPadding(0, dp(12), 0, 0) }
        credit = text("", 14f, 0.7f)
        about = text("", 14f, 0.85f).apply { setPadding(0, dp(6), 0, dp(6)) }
        c.addView(title); c.addView(credit); c.addView(about)
        next = button("Next picture", true) { Schedule.next(this) }
        actions = column().apply {
            setPadding(0, dp(4), 0, 0)
            addView(row(next))
            addView(row(button("Previous") { Rotator.previous() }, button("Save to Gallery") { save() }))
            addView(row(button("More…") { more(it) }))
        }
        c.addView(actions)
    }

    private fun more(anchor: View) = PopupMenu(this, anchor).apply {
        fun item(s: String, f: () -> Unit) = menu.add(s).setOnMenuItemClickListener { f(); true }
        if (page.isNotEmpty()) item("About this picture") { open(page) }
        if (!Step.WALLPAPER.done(this@MainActivity)) item(Step.WALLPAPER.action) { chooseWallpaper() }
        item("Add the info box widget") { addWidget() }
        item("Never show this picture again…") { ban() }
    }.show()

    private fun save() = Rotator.background.execute {
        val said = try {
            val p = Rotator.current()
            if (p == null) "No picture yet"
            else if (Gallery.save(this, p)) "Saved to your Gallery, in the album Wallpaper Rotator" else "Already in your Gallery"
        } catch (e: Exception) {
            Log.w(Rotator.TAG, "save: $e")
            "Couldn't save the picture"
        }
        runOnUiThread { toast(said) }
    }

    // ---- setting up

    /** One step at a time, at the top of the window, until nothing is left. */
    private fun showSetup() {
        val step = Step.next(this)
        setup.visibility = if (step == null) View.GONE else View.VISIBLE
        setup.removeAllViews()
        if (step == null) return
        setup.addView(text("Setting up: step ${step.ordinal + 1} of ${Step.entries.size}", 13f, 0.7f))
        setup.addView(text(step.title, 20f).apply { isAccessibilityHeading = true })
        setup.addView(text(step.about, 14f, 0.85f).apply { setPadding(0, dp(4), 0, dp(8)) })
        setup.addView(row(
            button("Not now") { step.skip(); showSetup() },
            button(step.action, true) {
                when (step) {
                    Step.WALLPAPER -> chooseWallpaper()
                    Step.WIDGET -> addWidget()
                    Step.BATTERY -> allowBackground()
                }
            },
        ))
    }

    @SuppressLint("BatteryLife") // changing the picture in the background is what the app is for
    private fun allowBackground() {
        val me = Uri.fromParts("package", packageName, null)
        try { startActivity(Intent(Settings.ACTION_REQUEST_IGNORE_BATTERY_OPTIMIZATIONS, me)) } catch (e: ActivityNotFoundException) {
            startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, me))
        }
    }

    private fun ban() {
        val asked = shownPath
        if (asked.isEmpty()) return
        AlertDialog.Builder(this).setTitle("Never show this picture again?")
            .setMessage("“${title.text}” won’t come back, and a new picture takes its place. This can’t be undone.")
            .setPositiveButton("Never show it") { _, _ ->
                Rotator.background.execute {
                    // It may have changed by itself while the question was open.
                    val same = Rotator.current()?.path == asked
                    if (same) Core.ban()
                    runOnUiThread { if (same) Schedule.next(this) else toast("The picture had already changed, so nothing was removed") }
                }
            }
            .setNegativeButton("Cancel", null).show()
    }

    private fun show() {
        next.isEnabled = !Rotator.busy
        next.text = if (Rotator.busy) "Finding a picture…" else "Next picture"
        Rotator.background.execute {
            val p = try { Rotator.current() } catch (e: Throwable) { null }
            val rest = Core.health()
            val newer = Rotator.update()
            val thumb: Bitmap? = if (p != null && p.path != shownPath) try { PhoneHost.decode(File(p.path), 1400) } catch (e: Throwable) { null } else null
            runOnUiThread {
                health.text = if (rest.isEmpty()) "" else "Resting after errors:\n$rest"
                health.visibility = if (rest.isEmpty()) View.GONE else View.VISIBLE
                update.text = "⬆ Version $newer is ready. Download it"
                update.visibility = if (newer.isEmpty()) View.GONE else View.VISIBLE
                actions.visibility = if (p == null && Rotator.problem.isEmpty()) View.GONE else View.VISIBLE
                if (p == null) {
                    if (!Rotator.busy && Rotator.problem.isEmpty()) Schedule.next(this) // opened for the first time
                    title.text = if (Rotator.problem.isEmpty() || Rotator.busy) "Finding your first picture…" else "No picture yet"
                    credit.text = Rotator.problem
                    return@runOnUiThread
                }
                if (thumb != null) {
                    image.setImageBitmap(thumb)
                    shownPath = p.path
                }
                title.text = p.title
                credit.text = listOf(p.credit, p.source).filter { it.isNotBlank() }.distinct().joinToString(" · ")
                about.text = p.description
                about.visibility = if (p.description.isBlank()) View.GONE else View.VISIBLE
                page = p.page
            }
        }
    }

    private fun chooseWallpaper() {
        val direct = Intent(WallpaperManager.ACTION_CHANGE_LIVE_WALLPAPER)
            .putExtra(WallpaperManager.EXTRA_LIVE_WALLPAPER_COMPONENT, ComponentName(this, RotatorWallpaper::class.java))
        try { startActivity(direct) } catch (e: ActivityNotFoundException) {
            try { startActivity(Intent(WallpaperManager.ACTION_LIVE_WALLPAPER_CHOOSER)) } catch (e: ActivityNotFoundException) {
                toast("Choose Wallpaper Rotator in Settings → Wallpaper")
            }
        }
    }

    private fun addWidget() {
        val m = AppWidgetManager.getInstance(this)
        if (!m.isRequestPinAppWidgetSupported || !m.requestPinAppWidget(ComponentName(this, InfoWidget::class.java), null, null)) {
            toast("Hold an empty spot on the home screen, then Widgets → Wallpaper Rotator")
        }
    }

    // ---- settings

    private fun settings(c: LinearLayout) {
        c.addView(heading("Links"))
        for (pair in InfoWidget.LINKS.chunked(2)) {
            c.addView(row(*pair.map { (_, e, url) -> button("$e  ${Uri.parse(url).host!!.substringBefore('.')}") { open(url) } }.toTypedArray()))
        }

        val prefs = Rotator.prefs
        c.addView(heading("Changing"))
        val spinner = Spinner(this)
        spinner.adapter = ArrayAdapter(this, android.R.layout.simple_spinner_dropdown_item, Schedule.INTERVALS.map { "Every " + it.second.replaceFirstChar(Char::lowercase) })
        spinner.setSelection(Schedule.INTERVALS.indexOfFirst { it.first == prefs.getInt("minutes", 60) }.coerceAtLeast(0))
        spinner.onItemSelectedListener = object : AdapterView.OnItemSelectedListener {
            override fun onItemSelected(p: AdapterView<*>?, v: View?, i: Int, id: Long) {
                val m = Schedule.INTERVALS[i].first
                if (m == prefs.getInt("minutes", 60)) return
                prefs.edit().putInt("minutes", m).apply()
                Schedule.apply(this@MainActivity, true)
            }
            override fun onNothingSelected(p: AdapterView<*>?) {}
        }
        c.addView(spinner, LinearLayout.LayoutParams(MATCH_PARENT, dp(48)))
        c.addView(toggle("Download on Wi-Fi only", "wifiOnly", true))
        c.addView(toggle("Pause changing", "paused", false))
        c.addView(text("If the pictures stop changing, set Battery to Unrestricted: Samsung puts apps it thinks are unused to sleep.", 13f, 0.7f))
        c.addView(row(button("App battery settings") {
            startActivity(Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, Uri.fromParts("package", packageName, null)))
        }))

        c.addView(heading("Picture sources"))
        c.addView(text("Left is off, right is very often.", 13f, 0.7f))
        health = text("", 13f).apply { setTextColor(0xFFE08A1E.toInt()); visibility = View.GONE }
        c.addView(health)
        val list = column().apply { setPadding(0, 0, 0, 0) }
        c.addView(list)
        Rotator.background.execute {
            Rotator.start()
            val a = JSONArray(Core.sources())
            runOnUiThread { for (i in 0 until a.length()) a.getJSONObject(i).let { source(list, it.getString("name"), it.getString("label"), it.getInt("weight")) } }
        }
        c.addView(row(button("DeviantArt keys…") { deviantArt() }))

        c.addView(heading("About"))
        val v = packageManager.getPackageInfo(packageName, 0).versionName
        c.addView(text("Wallpaper Rotator $v. Pictures are checked for people on the phone itself; nothing you do is sent anywhere.", 13f, 0.7f))
        c.addView(row(button("Look for updates") { open("https://github.com/jamalxcode/WallpaperRotatorMac/releases/latest") }))
    }

    private fun source(c: LinearLayout, name: String, label: String, weight: Int) {
        c.addView(text(label, 15f).apply { setPadding(0, dp(10), 0, 0) })
        c.addView(SeekBar(this).apply {
            max = 5
            progress = weight
            contentDescription = label
            setPadding(dp(16), dp(10), dp(16), dp(10))
            setOnSeekBarChangeListener(object : SeekBar.OnSeekBarChangeListener {
                override fun onProgressChanged(s: SeekBar, v: Int, user: Boolean) {
                    if (user) Rotator.background.execute { Core.setWeight(name, v.toLong()) }
                }
                override fun onStartTrackingTouch(s: SeekBar) {}
                override fun onStopTrackingTouch(s: SeekBar) {}
            })
        }, LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT))
    }

    /** The user's own keys, kept in the app's private storage and never shown again. */
    private fun deviantArt() {
        val id = EditText(this).apply { hint = "Client ID"; inputType = InputType.TYPE_CLASS_NUMBER }
        val secret = EditText(this).apply {
            hint = "Client secret"
            inputType = InputType.TYPE_CLASS_TEXT or InputType.TYPE_TEXT_VARIATION_PASSWORD
        }
        val box = column().apply {
            addView(text("Keys for your own app from deviantart.com/developers. They stay on this phone. Then turn up the DeviantArt slider.", 14f))
            addView(id); addView(secret)
        }
        val b = AlertDialog.Builder(this).setTitle("DeviantArt").setView(box)
            .setPositiveButton("Save") { _, _ ->
                val i = id.text.toString().trim()
                val s = secret.text.toString().trim()
                if (i.isEmpty() || s.isEmpty()) toast("Both the ID and the secret are needed") else Rotator.background.execute {
                    val ok = try { Core.setDeviantArtKeys(i, s); true } catch (e: Exception) { false }
                    runOnUiThread { toast(if (ok) "Saved" else "Couldn't save the keys") }
                }
            }
            .setNegativeButton("Cancel", null)
        if (Core.hasDeviantArtKeys()) b.setNeutralButton("Remove saved keys") { _, _ ->
            Rotator.background.execute { try { Core.setDeviantArtKeys("", "") } catch (_: Exception) { } }
        }
        b.show()
    }

    // ---- small helpers

    private fun toggle(label: String, key: String, default: Boolean) = Switch(this).apply {
        text = label
        textSize = 16f
        minHeight = dp(48)
        isChecked = Rotator.prefs.getBoolean(key, default)
        setOnCheckedChangeListener { _, on ->
            Rotator.prefs.edit().putBoolean(key, on).apply()
            Schedule.apply(this@MainActivity, true)
        }
        layoutParams = LinearLayout.LayoutParams(MATCH_PARENT, WRAP_CONTENT)
    }

    private fun open(url: String) {
        try { startActivity(Intent(Intent.ACTION_VIEW, Uri.parse(url))) } catch (e: ActivityNotFoundException) { toast("No browser found") }
    }

    private fun toast(s: String) = Toast.makeText(this, s, Toast.LENGTH_LONG).show()
    private fun dp(v: Int) = TypedValue.applyDimension(TypedValue.COMPLEX_UNIT_DIP, v.toFloat(), resources.displayMetrics).toInt()
    private fun column() = LinearLayout(this).apply { orientation = LinearLayout.VERTICAL; setPadding(dp(20), dp(12), dp(20), dp(12)) }
    private fun scroll(v: View) = ScrollView(this).apply { addView(v) }
    private fun text(s: String, size: Float, a: Float = 1f) = TextView(this).apply {
        text = s
        textSize = size
        alpha = a
        setTextColor(obtainStyledAttributes(intArrayOf(android.R.attr.textColorPrimary)).run { getColor(0, 0).also { recycle() } })
    }
    private fun heading(s: String) = text(s, 19f).apply { setPadding(0, dp(20), 0, dp(4)); isAccessibilityHeading = true }
    private fun button(s: String, main: Boolean = false, f: (View) -> Unit) = Button(this).apply {
        text = s
        isAllCaps = false
        stateListAnimator = null
        minHeight = dp(48)
        setBackgroundResource(if (main) R.drawable.button_primary else R.drawable.button_tonal)
        setTextColor(getColor(if (main) R.color.on_primary else R.color.on_tonal))
        setOnClickListener(f)
    }
    private fun row(vararg v: View) = LinearLayout(this).apply {
        gravity = Gravity.CENTER_VERTICAL
        v.forEach { addView(it, LinearLayout.LayoutParams(0, WRAP_CONTENT, 1f).apply { setMargins(dp(4), dp(4), dp(4), dp(4)) }) }
    }
}
