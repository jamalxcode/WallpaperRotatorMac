# Design ideas

Ideas for Wallpaper Rotator that aren't built yet, from the review in November 2026. Each has a
rough size: **S** (an afternoon), **M** (a day or two), **L** (more).

Already done from that review: the current picture's title and credit in the info box, and the
reorganised menu-bar menu (v1.6.2–v1.6.3). Since then the box also links to video.sala.company and
radio.sala.company (v1.6.6), got outlined text, a compact calendar and alternating market rows
(v1.6.7–v1.6.9). v1.7.0 stopped most wasted downloads and cut memory use, v1.7.1 shrinks each new
picture to the display (lighter on smaller Macs), v1.8.0 added a tiny 1-day chart to each market row,
v1.9.0 shows this month and next side by side on a dotted grid, v1.9.1 judges a small preview
(shape, repeats, people) before downloading, and v1.9.2 puts the picture line on a solid tab that
turns white or black to match the wallpaper behind it. v1.10.0 added WTI and the US and euro area 10-year yields
to the market rows. December 2026 (v1.11.0–v1.12.0) added the Windows version, five sources (The Met,
Art Institute of Chicago, APOD, Live Earth, Openverse), a picture folder setting, and two code reviews'
worth of stability fixes; see [the Windows critique](#windows-critique-december-2026) below. v1.10.1
centred the picture tab and feathered its border, and v1.14.0 brought four Windows features to the
Mac: picture descriptions, source health, the pause mark and region formats. After that the Mac got
the global shortcuts, and the 7 December critique's fixes (see below), released as v1.15.0. v1.15.1
added 📰 for news.sala.company, v1.15.2 moved the weather icon beside the temperature and gave 📺 📻 📰
a white glow, and v1.15.3 lets the update check fall back to the releases page when GitHub's API
says "Forbidden". v1.15.4 reads the releases page first, v1.15.5 made each market's mini chart open
on TradingView, and v1.15.6 put 🔥 for heat.sala.company between 📻 and 📰. v1.15.7 fixed the nightly
Sources check (APOD reads more days, Openverse skips rawpixel, Commons "too busy" answers are errors,
Wildlife tries three subjects) and let back in 3,113 square pictures turned away before the matte. v1.17.0
to v1.18.1 brought [the Android version](#android), and stronger word filters for all three apps. v1.19.0 and v1.19.1
added the coffee cup for Keep Screen On, and v1.20.0 put the PC's processor, memory, battery and drives in the
Windows info box. v1.21.0 keeps going when the picture drive disappears, says when changes fail, replaces empty titles,
and lets the Windows box be moved, resized and faded. v1.21.1 gave the bars in its PC line a border and a shadow, and v1.21.2 takes
catalogue numbers, file names and markup off titles in all three apps. v1.22.0 adds GPU use to the PC line. v1.23.0 adds prayer times to the box on Mac and Windows, v1.23.1 the city, country and flag they're for, v1.23.2 highlights the current prayer instead of the next, v1.23.3 makes the world clocks 30% slimmer, and v1.24.0 searches wider, repeats better, keeps a day of history and lets the Mac's box be moved. v1.24.1 always highlights a prayer, Fajr until Dhuhr, and v1.24.2 puts the prayer row on a green band that opens rahmahinstitute.com. v1.25.0 adds a shield to the Mac's box that turns ExpressVPN on and off, and v1.26.0 the same to the Windows box. v1.26.1 adds ZEC after BTC in the markets on Mac, Windows and Android. v1.26.2 adds 📖 for reader.sala.company, between 🔥 and 📰. v1.26.3 gives the box a cloudy background on Mac and Windows: the wallpaper behind it is blurred. v1.26.4 makes the shield offer ExpressVPN's download page when it isn't installed. v1.26.5 swaps the solid white or black tab behind the picture's title for shadowed white letters on a grey blur, and pointing at an icon shows its name in a black tag.

## Twenty ideas (28 December 2026)

Asked for to make the app "more fun and useful". **Prayer times are done** (v1.23.0). Suggested to go first: favourites, a limit on
one subject per hour, the coffee timer and moods by time of day.

**New ones:**

- **Match the weather (M):** misty forests when it rains, snow and ice on a hot day.
- **Theme days (S–M):** Space Monday, Ocean Tuesday, or topics you choose.
- **Special occasions (M):** fitting pictures for Ramadan, Eid, national days, eclipses and full moons.
- **Guess the place (M):** the title stays hidden until you click, and the app keeps score.
- **On this day (S–M):** a NASA picture or artwork linked to today's date.
- **More like this (M):** one click brings similar pictures for the next hour.
- **Coffee timer (S):** keep the screen on for 30 minutes, 1 hour or 2 hours, while the cup slowly empties.
- **Focus timer (S–M):** 25 minutes of work, then a new wallpaper as the signal for a break.

**Already described below:** favourites, moods by time of day, your own photos, a screensaver, learning from skips, a limit on one
subject, a picture per display, the next calendar event, choosing what the box shows, what's on now under 📻 and 📰, and keeping the
box off the picture's subject.

## Third critique (29 December 2026)

From three weeks of the Mac's log, its settings and the code. **Done in v1.24.0:** wider searches, better repeats, an honest message when
there's nothing new, fewer failed changes, second chances after a busy server, moving the box on the Mac, a second way
into Commons for Wildlife, and history kept for a day only.

Still open:

- **A slower default (S)** and **favourites (S–M):** see below.
- **Choose what's in the box (M):** only the prayer times can be turned off.
- **Prayer settings (M):** city, method, Hanafi Asr, and whether the row starts on for new users.
- **More tests (M):** a third of the code runs in them on the Mac; clicks in the box and its name tags aren't covered there.
- **Measure again (S):** how many pictures a day are new, after a week on the new version.
- **Move the Mac's box by hand (S):** only tests have dragged it so far.
- **A day's limit on the log too (S):** it names the pictures shown, and is only limited to 2 MB.

## Second Windows critique (26 December 2026)

Twenty points from the log of 2–26 December, the running app (57 MB of private memory), its code and the settings screens.

**Done in v1.21.0:** using the app's own folder while the picture drive is missing; not marking pictures that couldn't be
saved as seen; a notification after three failures in a row; longer waits between tries; better titles; moving, resizing
and fading the info box; amber and red warnings and a choice of drives in the PC line. **In v1.21.2:** leftover codes in titles.

**Decided against (26 December):** an image check on Windows. YOLOX-Nano (3.7 MB, Apache 2.0) through Windows' machine learning
would catch pictures full of people, but not swimwear or skulls. The word filters stay.

Still open:

- **Try v1.21 by hand (S), first of all:** drag the box with the mouse, use the Drives menu, and take the picture drive out
  while the app runs.
- **Try the GPU bar under load (S):** compare it with Task Manager during a game or a video, and on a PC with an NVIDIA or Intel card.
- **Say when an update was only just published (S):** for a minute or so after a release, GitHub's latest-release page can still
  name the old one, and the app says "You're up to date". Asking the API too, when the user checks by hand, might catch it.
- **A slower default (S):** 4 minutes is up to 360 pictures a day; 15 would let each be noticed.
- **Favourites (S–M)** and **a limit on one subject per hour (S–M):** see below; the log had runs of fox pictures.
- **A box for the Smithsonian key (S):** the shared demo key ran out 17 times. A key works today, but only from config.json.
- **Choose what the info box shows (M):** a switch for each section, and the markets and cities.
- **Keep off the picture's subject (M):** put the box over the calmest part of each picture.
- **Titles in other scripts (S–M):** Arabic and Chinese show as boxes, because the box uses only Segoe UI.
- **Sign the program (S–M, costs money):** SmartScreen warns and Smart App Control can block it.
- **Pause for full-screen apps (S):** it keeps downloading and drawing behind games, films and presentations.
- **A picture per monitor (M),** and "main display only" as a setting in the window (it's only in config.json).
- **A more modern window (M):** sliders that follow dark mode, and a window that can be made larger.
- **Test the desktop behaviour in CI (M):** monitors changing and clicks in the info box have no automated checks.

## Mac critique (7 December 2026)

From five days of the app running on the owner's Mac: about 2,000 pictures logged over 5–7 December.

- **Sliders ignored — fixed.** NASA's image library supplied 1,154 pictures (57%) at "Rarely", while
  DeviantArt at "Very often" supplied 4 and Commons 1. Each batch was cut to 20 *before* dropping
  pictures already seen, so new ones were thrown away; the source then rested 15 minutes without a
  word, and NASA, which always has pictures, took its turns. Now new pictures are kept first, a second
  batch is tried, and an exhausted source says so in the log and on the Sources tab. The Met had the
  same bug inside its search (10 works picked before skipping seen ones); DeviantArt now reads
  further into each tag (800 results, not 200).
- **Dateline titles — fixed.** "CAPE CANAVERAL, Fla" (97 pictures), "KENNEDY SPACE CENTER, FLA" (73):
  NASA's title was a photo ID, and the description's dateline ended the "first sentence" at "Fla.".
- **Wasted shape checks — fixed.** 324 Met previews and 252 APOD probes were rejected as square or
  portrait. Those sources and the Art Institute now put such pictures (down to 3:4) on a blurred,
  darkened copy of themselves.
- **The same Earth photo — fixed.** EPIC (26) and GOES (109) views barely change hour to hour; GOES now
  comes at most every 3 hours and EPIC every 6.
- **Memory — fine.** 184 MB footprint after five days, 3.5 MB of Go heap, ~0.3 s CPU a minute. The
  1.28 GB "resident" figure is mostly shared system libraries. The 770 graphics buffers (IOSurfaces) grow by
  about two per picture change, but their memory in use stayed at 18 MB over 8 minutes of changes and
  after five days: system-side mappings macOS can reclaim, not a leak in the app.

Still open from it:

- **Measure the source mix again (S)** after a day on the new build.
- **A cap on one subject per hour (S–M):** NASA's searches still bring runs of one launch or one
  eclipse (29 "2024 Total Solar Eclipse", 29 "Artemis II Launch").

## Windows features the Mac doesn't have yet

Compared on 2 December 2026 by looking for the Mac's empty stand-ins (`os_darwin.go`) where Windows
does something. Four were brought over in v1.14.0 and the global shortcuts after it, and moving, resizing and fading the
info box on 29 December; these are left:

- **A notification when changes keep failing (S):** the Mac says so only in the window and the log (`notify`).
- **The computer's own figures in the info box (M):** v1.20.0's line with processor, memory, battery and drives.
  Left out on purpose: the owner asked for it on Windows only.
- **`--snapshot` (M):** draw each Settings tab, light and dark, to PNG files, so Mac layout changes can
  be checked without screen captures and kept as CI artifacts like the Windows ones.
- **Redraw only the clock strip (M):** Windows measured a full redraw at ~0.1 s a minute, so this is
  small; the Mac box redraws everything each minute too. v1.20.0 shows a way on Windows: its PC line is a
  small window of its own over the box.

Not worth bringing over: the fallback when no picture viewer is installed (the Mac has Preview), the
45-second wait after sign-in (macOS already starts login items late), Uninstall from the Apps list
(drag to the Bin), and restart after a crash (on the Mac that's a launchd agent, which is persistence
the owner hasn't asked for).

## Windows critique (December 2026)

From a day of the Windows version running on the owner's PC (2 December 2026): 50 pictures in five
hours from 12 sources, no crashes, no failed changes. Ranked by what the owner cares about most:
performance, stability, then features.

**Done in v1.13.0:** pictures decoded by Windows Imaging Component at the size needed, once per
change (one change's small copies: 841 ms and 472 MB allocated → 231 ms and 56 MB); the emoji font
unloaded after drawing and the box's buffers freed while it's off; a soft memory limit; APOD previews;
SHA-256-checked updates; a nightly source check in CI and window snapshots on every Windows CI build;
resting sources shown on the Sources tab, with the Smithsonian's demo key resting until it resets;
global shortcuts and `--next` / `--previous`; a Height slider for the box; screen-reader names for the
picture tiles. Left: redrawing only the box's clock strip (measured at ~0.1 s a minute, so not worth
the complexity yet), code signing and a winget listing (need an account), asking for a Smithsonian
key, notifications, per-monitor pictures, a jump list, and a content check.

**Done in v1.13.1 (measured with `WR_PPROF`):** live memory 62 MB → 22 MB, private memory 181 MB →
80 MB, working set 177 MB → 103 MB, CPU ~3.2 s → ~0.8 s a minute. The info box no longer keeps
~34 MB of drawing buffers between its once-a-minute redraws (and hands the memory back after each);
previews are written to the system temp folder instead of the picture folder (an SD card made each
preview check slow); the Recent thumbnails are decoded only while that tab is open; the garbage
collector runs at half the usual heap growth; APOD no longer keeps whole web pages alive.

### Performance

- **Memory: 180–220 MB for a tray app (M).** Measured with the box on: working set 182 MB after
  3 minutes, 219 MB after 4. Pictures are decoded at full size in Go (a 50-megapixel JPEG is
  ~75 MB while decoding), the info box keeps ~40 MB of reusable buffers, and the 13 MB emoji font stays
  loaded. **Fix:** decode through Windows Imaging Component, which scales while decoding like ImageIO
  does on the Mac (the biggest win); free the box's buffers while it's off; draw the four emoji the box
  uses once into small bitmaps and drop the font; set a soft memory limit (`debug.SetMemoryLimit`).
- **CPU: ~2.4 s per minute (M).** One change decodes the same picture four or five times: the repeat
  fingerprint, shrinking to the screen, the window's thumbnail, the Recent grid and the box's brightness
  check. **Fix:** decode once per change and derive every small copy from that.
- **The box redraws everything each minute for a clock change (M).** Keep the calendar, markets and
  panel as a cached layer and redraw only the clock strip; the full redraw is needed only when data
  changes.
- **Downloads thrown away as repeats (S).** 8 of ~70 full downloads were repeats caught after
  downloading. APOD, NOAA/Wildlife and Live Earth have no preview check; Wildlife could use Commons'
  500 px thumbnails like the Commons source does.

### Stability and trust

- **Unsigned program (S–M, costs money).** SmartScreen warns, and Smart App Control blocks it outright,
  which is the default on new Windows 11 PCs. Azure Trusted Signing (about $10 a month) signs releases
  in CI; a winget manifest (`winget install WallpaperRotator`) or a Store listing would also help people
  find and trust it.
- **Updates aren't verified (S).** The updater checks only that the file looks like Wallpaper Rotator.
  Publish a SHA-256 (or a minisign signature) with each release and check it before swapping.
- **Sources break silently (S–M).** This month the Met retired its search API and APOD's image links
  started redirecting; both just stopped producing pictures. A nightly CI job that runs
  `--once --dry --source X` for each source would catch it, and a **Sources health** line in the window
  (last picture, last error, resting until…) would show it.
- **Smithsonian's demo key runs out every day (S).** Five "DEMO_KEY limit" pauses in five hours. Ask
  for a free api.data.gov key in the window, and until then lower its weight automatically.
- **Windows UI code has no automated check (S).** Run `--snapshot` in the Windows CI job and keep the
  PNGs as build artifacts, so a layout or theme regression is visible in every PR.

### Features that fit Windows

- **Global hotkeys (S):** Win+Alt+→ next, Win+Alt+← previous, Win+Alt+Del never again
  (`RegisterHotKey`).
- **Notifications instead of dialogs (S–M):** "Update available" and "Couldn't fetch pictures" as tray
  notifications (Action Center) rather than modal dialogs.
- **A picture per monitor (M),** and the info box on a chosen monitor; today every display shows the
  same picture and the box is always on the main one.
- **Move the box freely (S):** a vertical position too, or "drag to place" mode, since it currently
  only slides left and right.
- **Taskbar jump list (S):** Next, Previous and Pause on the taskbar icon's right-click menu when
  the window is open.
- **Lock screen (L):** Windows lets desktop apps change the lock screen only with admin rights or
  through Store packaging; worth it only with a Store build.
- **Accessibility (S):** the pivot tabs read as plain buttons to screen readers, and the picture tiles
  have no names; give them roles and names (UI Automation).
- **Content check (L):** Windows has no built-in equivalent of Apple Vision's people and swimwear
  check; Windows ML with a small ONNX model could provide one.

## Fix first

### Stop wasting downloads — done in v1.7.0
About a quarter of downloads were thrown away as repeats. The list of recently seen pictures held
only 2,000 (about five days at one change a minute), so sources offered old pictures again. v1.7.0
remembers 20,000 (since v1.24.0 only those of the last 24 hours) and fingerprints a small preview (DeviantArt, Commons, Smithsonian) before the full
download. Commons was already filtered by size before downloading. v1.9.1 also runs Apple Vision's
people check on the preview (it gives the same answer as the full picture, within a point or two) and
drops NASA's wrong shapes using sizes from the search, which were 1,227 wasted lookups in two weeks.

### Measure v1.7.0 over a day (S)
Memory dropped from about 507 MB to 195 MB after the update, but the screen was locked soon after, so
it hasn't been measured over a full day of changes. Check memory, and how many downloads are still
thrown away (`skip` lines in the log), after a normal day.

### Done in v1.13.3
From the third critique: downloads checked by Content-Type before reading, so WebP and GIF files are
never fetched; photos of damage, wreckage and aftermath filtered; a quiet update check once a week
(alerts only when there's an update); the info box's clock, date order and temperature unit follow
Windows' region settings; a pause mark on the tray icon; a 45-second wait after sign-in; and an
"about this picture" line on Now Showing from sources that describe their pictures, with a
double-click on the picture to open it full size. The Mac got the description, the pause mark and
the region formats in v1.14.0 (it already checked for updates on its own). Still open from that list: per-monitor pictures and
a "more like this" button.

### More variety between sources — partly done in v1.13.2
v1.13.2 adjusts each source's weight to how many of the last 20 pictures it supplied, and keeps at
most 20 candidates per refill so one search topic can't fill a long stretch. Still open: a cap on
pictures of one subject or photo series per hour.

### More variety between sources (S–M)
A critique of the log on 30 November found 94% of one day's pictures came from Commons (693 of 740),
with runs of one subject: 88 different "Ruby-throated hummingbird" photos in two days, 25 of one lynx
project. Each counts as a new picture, so the repeat check can't help. Take turns between sources so
one can't win every time, and cap how many pictures may share a subject or photo series per hour.

### Slower default interval (S)
One change a minute is ~1,400 pictures a day, so none stays long enough to notice. A 10–15 minute
default, with a heart to keep a favourite up longer, would make each picture count.

### Guard the systray internals (S)
The Recent grid and the menu-bar on/off switch read private fields of fyne.io/systray (`statusItem`,
`menu`). Pin the library version and log a clear warning at startup if those fields are missing, so a
library update can't break them silently.

## Info box

- **Configurable (M):** choose the symbols (anything heat.sala.company tracks) and the cities. Its position, size and
  opacity can be set since v1.21.0 (Windows) and v1.24.0 (Mac).
- **Smart placement (M):** put the box over the calmest part of each picture, so it never covers the
  subject. The app already analyses every picture, so a detail map is cheap.
- **More cards (S–M each):** the next calendar event, sunrise and sunset, a heat.sala.company
  headline or a prediction-market figure.
- **Prayer times — done in v1.23.0 to v1.24.1 (28 and 29 December 2026).** One row under the time and weather, one prayer always highlighted, with
  the city, country and flag. v1.24.2 added a green band behind the row, which opens rahmahinstitute.com when clicked.
  Still open: a place other than the time zone's city (Jeddah gets Riyadh's times), a choice of method and Hanafi Asr, the Hijri
  date, a countdown, the Android widget, and seeing the row on a real Windows PC.
- **sala.company shortcuts (S–M):** choose which sites get an emoji (📺 video, 📻 radio, 📰 news, 🔥 heat, 📖 reader,
  🗺 maps…), and show what's on: the station playing on radio.sala.company under 📻, or the latest video
  under 📺.
- **Chart data from heat (S):** if heat.sala.company kept a day of prices per symbol, the mini charts
  wouldn't depend on Yahoo's unofficial endpoint.
- **See the Windows emoji glow on screen — done.** v1.19.1's glow follows each icon's shape; it was seen on the owner's
  desktop on 26 December 2026.
- **The PC line, what's left (S each, Windows):** a switch to hide it; network speed, the busiest apps and a three-day forecast, which the Rainmeter widgets had; and trying it on a PC
  without a battery and trying each of its clicks, which are only covered by tests of where they are.
- **About this picture (S):** the description now shows on Now Showing (v1.13.3 Windows, v1.14.0
  Mac). Still open: click the title in the box to see it, where it was taken and a link to the original.
- **The VPN shield, what's left (Mac v1.25.0, Windows v1.26.0, download offer v1.26.4):** a menu of countries (S–M), a timer that
  disconnects (S), connecting by itself on unknown Wi-Fi (M), and trying the download offer on a computer without ExpressVPN.
- **Name tags, what's left (v1.26.5):** trying them with a real mouse on both systems (S), tags on the time, the weather and the
  Windows PC line (S), and names on the Android widget, where nothing can be pointed at (S).
- **Buttons for the owner's own apps (M):** a second row that opens them, or offers the newest download from GitHub when one isn't
  installed. Suggested on 31 December 2026.
- **US market holidays (S):** the list stops after 2027. Compute the rules, or read the dates from heat.
- **Calendar click (tried, removed in v1.6.5):** opening Smart Cal's drop-down from the month didn't
  work reliably. Smart Cal answers a Finder-style "reopen" by showing its panel, but centred when it
  can't see its menu-bar icon. A dedicated Smart Cal URL scheme or notification would make this
  reliable.

## Choosing pictures

- **Favourites (S–M):** a ♥ in the menu and window, and a "Favourites only" source.
- **Time-of-day mood (M):** bright pictures by day, calmer and darker ones at night (a brightness score
  per picture).
- **Learn from skips (M):** show less of what you skip or ban quickly, more of what you save.
- **Topics (M–L):** themes like space, oceans, mountains, Islamic art or calligraphy, across all sources.
- **New sources (S each):** Unsplash (free key), Rijksmuseum, Bing's daily image, Earth View. (NASA's
  Astronomy Picture of the Day was added in v1.11.0.)
- **Your own pictures (M):** a Photos album or a folder as a source, next to the online ones.

## Desktop and displays

- **A different picture per display (M),** optionally from one theme.
- **Screensaver slideshow (M):** today's favourites as a screensaver.
- **Lock screen (M):** use the current picture there too, where macOS allows it.
- **A global shortcut for Never Show Again (S):** Next and Previous have theirs since v1.15.0.

## Sharing and control

- **Copy Image / Share… (S):** AirDrop, Messages, from the menu and window.
- **Shortcuts app actions (M):** Next wallpaper, Pause, Show Info Box, "pictures from this topic", so a
  Focus mode can switch to calm pictures.
- **Phone companion page (L):** a page on go.sala.company showing what's on the Mac's desktop.

## Housekeeping

- **Picture-of-the-day history (M):** a calendar of what was shown each day. It would need a list of its
  own, since history is kept for 24 hours only, at the owner's wish.
- **Cleveland previews (S):** its smallest image is ~850 KB, so it gets no preview check; a resized
  IIIF URL, if it offers one, would fix that.
- **Storage setting (S):** how many past pictures to keep, instead of up to 35 from the last 24 hours.
- **Split `settings_darwin.m` (M):** about 900 lines of hand-built window code; one file per tab would
  make changes safer.
- **Notarisation:** needs a paid Apple Developer account; without it, new users see a Gatekeeper
  warning on first open.

## Android
Released on 23 December 2026 (v1.17.0–v1.18.1). Two critiques that day are done: pictures and crops that suit a phone,
retries, less memory, an update notice, a guided first run, clearer buttons, Save to Gallery and better framed art.
Still open:

- **Try it on a real Fold (S):** first of all. How One UI treats a live wallpaper on the lock and cover screens, sizes
  the widget, reports page swipes (wide pictures pan with them) and puts apps to sleep is all untested.
- **A stronger content check on the phone (M):** the word filters are the only thing that stops skulls and grim pictures
  there, since ML Kit has no labels for them.
- **Different pictures for each screen (M):** a tall one for the cover, a squarer one inside.
- **Smarter crops (M):** crops follow what stands out, not what the subject is; one chose reeds over a sunset.
- **Change on unlock, on unfolding or on a double tap (S).**
- **Choose your own markets and clocks (M)** for the widget.
- **Recent pictures (S):** the Mac's grid, for the five that are kept.
- **Date old prices on Mac and Windows too (S):** the box there shows only the time of the figures, even when they're
  days old. The Android widget shows the date.
