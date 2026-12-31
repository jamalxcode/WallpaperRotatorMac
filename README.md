<p align="center"><img src="assets/icon.png" width="160" alt="Wallpaper Rotator icon"></p>

<h1 align="center">Wallpaper Rotator for Mac, Windows and Android</h1>

<p align="center">
A tiny menu-bar (Mac) and system-tray (Windows) app, and a live wallpaper with a widget (Android, made for folding phones),
that changes your wallpaper through the day with
<b>public-domain</b> pictures: nebulae and Earth from orbit, wildlife and national parks,
landscape paintings from museum collections, and optionally art from DeviantArt.
</p>

<p align="center">
<a href="https://github.com/jamalxcode/WallpaperRotatorMac/actions/workflows/ci.yml"><img src="https://github.com/jamalxcode/WallpaperRotatorMac/actions/workflows/ci.yml/badge.svg" alt="Windows check"></a>
<a href="https://github.com/jamalxcode/WallpaperRotatorMac/releases/latest"><img src="https://img.shields.io/github/v/release/jamalxcode/WallpaperRotatorMac" alt="Latest release"></a>
<a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-blue" alt="MIT license"></a>
</p>

## Install

**[⬇ Download Wallpaper Rotator](https://github.com/jamalxcode/WallpaperRotatorMac/releases/latest/download/WallpaperRotator.zip)**
(always the newest version), unzip it, and drag **WallpaperRotator.app** to Applications. Older
versions are on the [releases page](https://github.com/jamalxcode/WallpaperRotatorMac/releases). It's a universal app (Apple silicon and Intel) and
needs macOS 13 or later.

The app isn't notarized by Apple (that needs a paid developer account), so the first time you open
it macOS blocks it. Go to **System Settings → Privacy & Security**, scroll down, and click
**Open Anyway**.

**Or build it yourself:** you need [Go](https://go.dev/dl/) 1.23+ and the Xcode Command Line Tools
(`xcode-select --install`).
```bash
git clone https://github.com/jamalxcode/WallpaperRotatorMac.git
cd WallpaperRotatorMac
make install    # builds WallpaperRotator.app, copies it to /Applications, opens it
```

### Windows
**[⬇ Download Wallpaper Rotator for Windows](https://github.com/jamalxcode/WallpaperRotatorMac/releases/latest/download/WallpaperRotator-Windows.zip)**,
unzip it, put **WallpaperRotator.exe** somewhere permanent (for example `C:\Users\<you>\Apps`) and
open it. It needs Windows 10 or 11 and nothing else.

The program isn't code-signed, so SmartScreen may say "Windows protected your PC": click **More info →
Run anyway**. With **Smart App Control** turned on, Windows blocks unsigned programs completely; there is
no way around that short of a paid code-signing certificate.

**Or build it yourself:** you need [Go](https://go.dev/dl/) 1.23+ (no C compiler):
```powershell
git clone https://github.com/jamalxcode/WallpaperRotatorMac.git
cd WallpaperRotatorMac
go build -trimpath -ldflags "-H windowsgui" -o build\WallpaperRotator.exe .
```

#### How the Windows version differs
It's the same program (the pictures, sources, filters, history, info box and updates are shared code);
only the parts that talk to the system are Windows-specific.

- **The tray icon** replaces the menu-bar icon, and sits in the taskbar corner rather than under "^".
  Left-click it to open the window, right-click for the menu (**Open Wallpaper Rotator** … **Exit**).
  **Recent Wallpapers** is a submenu: click to open in Photos, Shift-click to use as wallpaper.
- **Looks like Windows:** the window follows light or dark mode, high contrast and your accent colour
  (and switches when you change them), with Windows 11's Mica title bar. Ctrl+Tab switches tabs, Alt
  shows each button's shortcut key, and the window reopens where you left it.
- **Start menu and Settings → Apps:** the first start adds Wallpaper Rotator to the Start menu
  (right-click it there → **Pin to Start**) and to **Settings → Apps → Installed apps**, whose
  **Uninstall** removes the program, its shortcut and sign-in start (and, if you choose, its settings
  and downloads; pictures you saved are kept).
- **Stays running:** it starts at sign-in, and Windows restarts it if it ever crashes or hangs.
- **Shortcuts from anywhere:** Win+Alt+→ / ← for the next and previous picture (if another program
  already holds those, Win+Alt+Page Down / Page Up, then Ctrl+Win+Alt+→ / ←; the General tab shows
  which are in use). `WallpaperRotator.exe --next` and `--previous` do the same from a shortcut or
  script.
- **Info box position, size and opacity:** **Move or Resize…** on the General tab puts a frame over the box: drag it
  to move, drag its corner or scroll to resize (or use the arrow keys, + and −), then **Done**. An Opacity slider makes the box fainter.
- **If the picture drive goes away** (an SD card taken out, a full disk), pictures go to the app's own folder until it's
  back. After three failed changes in a row a notification says why, and the app tries less and less often, up to every 30 minutes.
- **Double-click the picture** on Now Showing to open it full size.
- **Region settings** come from Settings → Time & language → Language & region → Regional format.
- **Easy on sign-in:** when started at sign-in it waits 45 seconds before downloading, and it checks
  for updates once a week on its own, saying something only when there's a new version.
- **The window** has the Mac's tabs plus **Recent**, a 3×3 grid of the last nine pictures (click to see one full size,
  right-click to put one back). There's no Dock, so the "Show in menu bar / Dock" options aren't there;
  open the program again to bring up its window.
- **Start at login** adds Wallpaper Rotator to *Startup apps* (Task Manager / Settings → Apps → Startup),
  where you can also turn it off.
- **Pauses** while the screen is locked or the display is off, on **energy saver / battery saver**, and on
  **metered connections** (instead of Low Power Mode and hotspots).
- **Keep Screen On** uses a Windows power request instead of `caffeinate`.
- **The info box** sits just above the desktop and below every other window, on the main display, and clicks pass through it. Its weather icons are
  emoji, the clock and weather links open the Clock and Weather apps, and the tiny market charts open TradingView.
- **Your PC in the info box:** a line with processor use, GPU use (its busiest part, as in Task Manager; left out if the PC doesn't report it), memory, battery (⚡ when plugged in) and the free space on up to
  three drives (choose them with **Drives…** on the General tab), updated every two seconds. Low battery, high memory use and
  nearly full drives turn amber, then red, in bars with a border and shadow that show on any wallpaper (memory at 80% and 90% used, drives at 90% and 95% full, battery at 20% and 10% left). Click CPU, GPU or Memory for Task Manager, Battery for power settings, or a drive to open it.
- **No on-device image check:** Apple's Vision framework has no Windows counterpart here, so the safe
  searches and word filters (below) do the work, plus **Never Show This Again**.
- **Files** live in `%LOCALAPPDATA%\WallpaperRotator` (settings, history, recent pictures and the log,
  `WallpaperRotator.log`). Saved pictures go to `Pictures\Wallpapers`.
- **Updates** download `WallpaperRotator-Windows.zip`, swap in the new program and restart.

### Android
**[⬇ Download Wallpaper Rotator for Android](https://github.com/jamalxcode/WallpaperRotatorMac/releases/latest/download/WallpaperRotator-Android.apk)**

It needs Android 12 or later on a 64-bit phone, and its layouts are sized for folding phones such as the Galaxy Z Fold 7 and Fold 8.

<p align="center"><img src="assets/android-widget.png" width="600" alt="The info box widget: time, links, weather, world clocks, calendar and markets"></p>

1. On a Samsung phone, turn off **Settings → Security and privacy → Auto Blocker** (it blocks every app from
   outside the Play Store and Galaxy Store). You can turn it back on after installing.
2. Open the downloaded file on the phone, and allow your browser or My Files to install apps when asked.
3. Open the app. It fetches a picture and walks you through three steps: the live wallpaper, the info box widget,
   and permission to run in the background, without which the phone may put the app to sleep and stop the changes.
   If your phone keeps separate home screens for the cover and the inside, add the widget on each.

To update, download the new version and open it; your settings stay. The app tells you when there is one.

#### How the Android version differs
The sources, word filters, repeat checks, weather and prices are the same code as on Mac and Windows; the app
around them is written for Android, in [`android/`](android).

- **Pictures that suit a phone:** tall and squarish pictures come first, since a wide photo loses about two thirds
  of itself on the cover screen. From Wikimedia's featured pictures, those shapes are limited to nature, places and
  space, because the rest are mostly portraits, statues and history. Crops are placed around what stands out in the picture, not always its middle.
- **Folding:** each screen gets its own crop of the same picture, redrawn as you fold or unfold. A painting
  that would lose too much is shown at least two thirds whole, over a blurred copy, and museum pieces much wider
  than they are tall are skipped.
- **The info box is a widget** that changes with its size: only 📺 📻 🔥 📖 📰, then the time and weather, then
  world clocks, markets and the calendar. Tap a market to open its TradingView chart.
- **Changes every 15 minutes to once a day** (hourly at first; Android allows no less than 15 minutes), on Wi-Fi
  only unless you say otherwise. The widget's weather and prices refresh every 30 minutes; tap ⟳ for now.
- **Light on storage:** only the last 5 pictures stay on the phone, the current one included, in the app's
  private folder (in your Gallery only if you save one). Older ones are deleted at each change.
- **No full-resolution downloads:** the app asks for a screen-sized copy wherever the source offers one, refuses
  files over 6 MB, and stores each picture no taller than the Fold's cover screen (2,520 px).
- **Save to Gallery** copies the current picture, at the size it was downloaded for the phone, to the album
  *Wallpaper Rotator*. It stays there until you delete it.
- **A failed change is tried again** after 2, 5, 15 and 30 minutes instead of waiting for the next turn.
- **Update notice:** once a day the app asks GitHub for the newest version, and says so in its window and on the
  widget when there is one. You download and open it yourself.
- **Next wallpaper** is on the widget and can be added to Quick Settings.
- **Image check on the phone:** Google's ML Kit looks for people and swimwear, using models inside the app.
  Pictures aren't sent anywhere, and one that can't be checked is skipped. It doesn't recognise skulls; the word
  filters handle those. The check runs in a process of its own that ends after each change, to free its memory.
- **Not there:** recent-pictures grid, prayer times, Keep Screen On, and installing updates by itself.

## Using it
The app's window opens whenever you start the app yourself (Finder, Launchpad, Spotlight) or click
its Dock icon, and stays hidden when macOS starts it at login. It has four tabs:

- **Now Showing**: the current picture, a few lines about it when the source describes its pictures
  (NASA, APOD, Commons, the Met, Cleveland, Smithsonian, Art Institute, Live Earth), Previous / Next,
  Never Show This Again, Open Image Page, Save to Pictures and Pause.
- **Sources**: how often to change and how often each source appears, plus any source that's resting
  after an error (an API that changed, the Smithsonian's daily demo-key limit) and until when.
- **DeviantArt**: your keys.
- **General**: Start at login, Low Power Mode, **Show in menu bar** / **Show in Dock** (one of the
  two always stays on; without the Dock icon the app is also left out of ⌘-Tab and Force Quit), and
  the info box.

**Window → Wallpaper Rotator** (⌘0) opens the current picture, and **Wallpaper Rotator → Settings…**
(⌘,) opens the settings tabs. Both are also in the menu-bar icon's menu, and the Dock icon's menu
has Next Wallpaper and Settings…. The window opens on the desktop you're using, where you last put it.

⌘W closes the window, ⌘Q quits, and the usual editing shortcuts work in the text fields. **Help →
Wallpaper Rotator Help** opens this page.

### The menu-bar menu
Grouped by what each part is for:

1. **Now showing:** the picture's title and credit, **Open Image Page**, **Save to Pictures**.
2. **Changing:** **Next Wallpaper**, **Previous Wallpaper**, **Never Show This Again**, **Pause / Resume**.
3. **Recent Wallpapers:** a 3×3 grid of the last 9 pictures. Click one to open it, with the others,
   in Preview; ⌥-click it to put it back on your desktop.
4. **What gets picked:** **Change Every ▸** and **Sources ▸**.
5. **On/off options** (a checkmark shows which are on): **Show Info Box**, **Keep Screen On**,
   **Start at Login**.
6. **The app:** **Show Wallpaper Rotator**, **Settings…**, **Check for Updates…**, then **Quit**.

While changes are paused (by hand, or automatically while the screen is locked, on Low Power Mode or
a hotspot) the menu-bar icon gets a small pause mark in its corner.

**Shortcuts from anywhere:** ⌃⌥⌘→ next picture, ⌃⌥⌘← previous (if another app holds those,
⌃⌥⌘] / ⌃⌥⌘[, then ⌃⌥Page Down / Page Up; Settings → General shows which are in use). From a script,
`/Applications/WallpaperRotator.app/Contents/MacOS/WallpaperRotator --next` (or `--previous`) asks the
running app to do the same.

**Keep Screen On** stops the display and the Mac from sleeping (it runs macOS's `caffeinate`). A ☕
shows next to the menu-bar icon while it's on, and it's remembered across restarts and updates. The coffee
cup in the info box is the same switch.

### The info box
Turn on **Show Info Box** in the menu-bar menu (or **Show the info box on the desktop** in Settings →
General) for a panel in the middle of the main display, over every wallpaper. **Settings → General → Move or Resize…**
puts a frame over it: drag it to move, drag its corner or scroll to resize, then **Done**. The Opacity slider makes it
fainter, and on the Mac **Reset** puts it back as it was. It shows:

- the time, date and weather where you are (the city comes from your Mac's time zone; weather from
  [Open-Meteo](https://open-meteo.com)), refreshed every 30 minutes. The clocks and date follow your
  region settings: 12- or 24-hour time (System Settings → General → Date & Time), the order of day,
  month and year, and °C or °F (General → Language & Region);
- the day's [prayer times](#prayer-times) in one row on a see-through green band, the current one on a softly blurred blue highlight,
  with the city, country and flag they're for in small letters underneath;
- New York, London, Singapore and Tokyo times, in a slim strip;
- this month and next side by side on a dotted grid, with today highlighted;
- the day's moves for BTC, ZEC, XAUT, SPY, QQQ, DIA, XSD, AIQ and WTI crude oil from
  [heat.sala.company](https://heat.sala.company), refreshed every 10 minutes, plus the US and euro area
  10-year government bond yields from its [rates page](https://heat.sala.company/rates/) (US Treasury
  and ECB figures, daily; the move is shown in basis points). Rows alternate dark and light so each
  ticker is easy to follow to its price, and a line says whether the US market is open.
  Each row has a tiny chart: the last 24 hours for BTC, ZEC and XAUT, the latest session for the funds and
  oil (from Yahoo Finance's public chart data, since heat keeps daily closes only), and the last month
  for the yields. Click a tiny chart to open that asset's full chart on [TradingView](https://www.tradingview.com)
  (BTC → Bitstamp BTCUSD, ZEC → Coinbase ZECUSD, XAUT → OKX XAUTUSDT, the funds on their exchanges, yields on TVC, WTI as TVC USOIL);
- a coffee cup beside the time that keeps the screen on, like the Caffeine app: click it to switch
  **Keep Screen On**. It's full and steaming with an amber glow while on, and empty while off;
- on Mac and Windows, a shield before the cup that turns [ExpressVPN](https://www.expressvpn.com) on and off. It's grey
  while off, amber with three dots while connecting, and green with a tick while on.
  It uses the location chosen in ExpressVPN, follows changes made there, and opens ExpressVPN first if it isn't running.
  Without ExpressVPN 14 or later it has a small blue arrow, and clicking it offers ExpressVPN's download page;
- a large 📺, 📻, 🔥, 📖 and 📰 linking to [video.sala.company](https://video.sala.company/),
  [radio.sala.company](https://radio.sala.company/), [heat.sala.company](https://heat.sala.company/),
  [reader.sala.company](https://reader.sala.company/) and [news.sala.company](https://news.sala.company/),
  each with a soft white glow so they read as buttons;
- a small black name tag over whatever you point at: **VPN off** (or where it's connected, such as **VPN Turkey**), **Coffee On** or
  **Coffee Off**, **Video**, **Radio**, **Heatmap**, **Reader** and **News**. The tiny charts and the prayer times have one too;
- on Windows, a line about your PC: processor use, GPU use, memory, battery and free space on each drive
  ([details](#how-the-windows-version-differs));
- the title and credit of the picture on your desktop (a picture its source calls only "Untitled" gets a line from its
  description or the artist's name instead, and catalogue numbers, camera file names and tags like "[4K UHD]" are taken off),
  centred at the bottom in white letters with a dark shadow, on a soft grey blur.

The panel is cloudy like frosted glass: the wallpaper behind it is blurred and slightly darkened, so busy pictures don't
compete with the text. The text is solid, outlined in dark with a soft glow so it reads on bright pictures too. It sits below windows and
desktop icons, and lets clicks through to the desktop except on its links: the time or world clocks
open **Clock**, the weather opens **Weather**, the prayer times open
[rahmahinstitute.com](https://rahmahinstitute.com/prayer-times), the shield switches ExpressVPN, the cup switches **Keep Screen On**, 📺, 📻, 🔥, 📖 and 📰 open their sites, and
"heat.sala.company" opens the site. Like the
pictures, it downloads nothing while the screen is locked, or on Low Power Mode or a phone hotspot
unless you've turned that pause off.

### Prayer times
Fajr, Dhuhr, Asr, Maghrib and Isha are in the info box on Mac and Windows. The highlight is on the prayer whose
time it is now: each one stays on until the next begins, so Fajr lasts until Dhuhr and Isha until Fajr. The next prayer's
time turns amber 15 minutes before it. Click the row to open
[rahmahinstitute.com/prayer-times](https://rahmahinstitute.com/prayer-times) in your browser. To hide it, untick the prayer times box in **Settings → General**.

- **Where:** the app doesn't track your location. It uses the main city of your computer's time zone, the one named at the top of the
  box, so the times follow when the time zone changes. On Windows the country in your region settings counts too. Elsewhere in a
  large country the times can be many minutes off: Jeddah gets Riyadh's.
- **How:** they're worked out on your computer from the sun's position, without internet, with the country's usual method (Kuwait,
  Umm al-Qura, Egypt, Karachi, Turkey, ISNA and others; the Muslim World League's elsewhere). Asr is the standard time, not the
  later Hanafi one. Where summer nights never get fully dark, Fajr and Isha are a share of the night.
- **How exact:** within a minute of [aladhan.com](https://aladhan.com) in the seven cities compared. A mosque's own times can still
  differ by a few minutes.

### Updates
Since v1.13.0 each release lists the SHA-256 of its downloads (`SHA256SUMS.txt`), and the updater
refuses a download that doesn't match.

Choose **Check for Updates…** from the Wallpaper Rotator menu, the menu-bar icon, or
the Dock icon. It asks GitHub for the latest release and, if there's a newer one, can download it,
replace the app and restart. Your settings, history and saved pictures are kept.

Since v1.15.4 the app reads the newest version from the
[latest release page](https://github.com/jamalxcode/WallpaperRotatorMac/releases/latest), which has no
hourly limit, and asks GitHub's API only for the "what's new" notes. The API allows 60 requests an hour
per internet address, shared by everything on the network, and says "Forbidden" after that, which
stopped updates on older versions. On a version before v1.15.3, wait an hour and try again, or use
the download link above.

> **Can't see the menu-bar icon?** On MacBooks with a notch, macOS hides icons that don't fit.
> Click the Dock icon to open the window, or ⌘-drag other icons off the menu bar.

### Saves battery and data
- **Doesn't download while you're away.** Changes are skipped while the screen is locked or the
  display is asleep, and it catches up once when you come back.
- **Pauses on Low Power Mode, phone hotspots and Low Data Mode** (you can turn this off).
- **Checks before downloading.** NASA's search results usually give each picture's size, so wrong
  shapes are dropped without another request; when they don't, it reads the first few KB of the file
  first. Other sources give sizes in their search results.
- **Judges a small preview first.** For NASA, DeviantArt, Commons and the Smithsonian it fetches a 500 px preview (about 50 KB) and checks its
  shape, whether it repeats a recent picture (even re-uploaded under another name), and whether people
  fill the frame, all before downloading the full file.
- **Light on memory.** Pictures are checked from small copies decoded by macOS, never at full size,
  and memory is handed back after each change. Each new picture is shrunk to just cover your largest
  display before it's set, because macOS keeps the wallpaper decoded in memory: a 7,000-pixel
  picture costs it several times what the screen needs (a 49 MB download became 4 MB). This helps
  most on Macs with less memory or a smaller screen. Saved pictures are kept at that size too. The info box redraws only when something changes (on Windows its PC line is drawn separately, every two seconds),
  and not at all while the screen is asleep or locked.
- **Works offline.** With no internet it rotates through recent pictures and your saved favourites.
- **Keeps a day of history.** The pictures it showed or turned down, their fingerprints, **Previous** and the recent pictures
  are forgotten, and their files deleted, after 24 hours (at the next new picture). So a picture won't return within a day unless the
  sources have nothing new; then the one unseen for longest comes back, and Settings says so. **Never Show This Again** and
  pictures you saved are kept for good. The log, which names the pictures, is limited by size instead.
- Each source's search results are cached and used up one at a time, so every API is queried rarely.
  Searches go through all of a source's results, not just the first pages. Only pictures you haven't seen are kept from each search. A source that fails is paused for 15
  minutes, or for 2 hours if it reports a rate limit; one whose searches turn up only pictures you've
  already seen is paused for 15 minutes too, and both show on the Sources tab ("out of new pictures").
  A picture whose server is only busy stays available for later.
- **Sliders mean what they say.** Each source's share follows its slider and how many of the last 20
  pictures it supplied. Before v1.15.0 a source that ran out of new pictures stepped aside silently, and
  NASA (which always has some) filled 57% of the pictures at "Rarely".

## Sources
| Source | What you get | License |
|---|---|---|
| [NASA Image Library](https://images.nasa.gov) | Nebulae, galaxies, launches, auroras, Earth from orbit | Public domain |
| **Wildlife & Nature**: [US Fish & Wildlife](https://www.fws.gov), [National Park Service](https://www.nps.gov), [NOAA](https://www.noaa.gov) via Wikimedia Commons | Wolves, puffins, whales, coral reefs, lightning, geysers | Public domain (`PD-USGov-*`) |
| [Wikimedia Commons Featured Pictures](https://commons.wikimedia.org/wiki/Commons:Featured_pictures) | Award-winning photos of nature, cities, animals | Only Public domain / CC0 files |
| [Cleveland Museum of Art](https://openaccess-api.clevelandart.org) | Landscape and seascape paintings, prints, early photos | CC0 |
| [Smithsonian American Art Museum](https://www.si.edu/openaccess) | Hudson River School, the American West | CC0 |
| [The Met](https://www.metmuseum.org/art/collection) | Landscape and seascape paintings | Public domain (Open Access) |
| [Art Institute of Chicago](https://www.artic.edu/collection) | Paintings: Monet, Van Gogh, Seurat, Cazin… | Public domain |
| [NASA Astronomy Picture of the Day](https://apod.nasa.gov) | Galaxies, nebulae, eclipses since 2010 | Only days whose credit doesn't say "Copyright" |
| **Live Earth**: [NOAA GOES-19](https://www.star.nesdis.noaa.gov/GOES/fulldisk.php?sat=G19), [NASA EPIC](https://epic.gsfc.nasa.gov) | The Americas right now (city lights at night, at most every 3 hours), or the whole sunlit Earth from 1.5 million km (at most every 6 hours); shown whole on black | Public domain |
| [Openverse](https://openverse.org) | Fun subjects: red pandas, puffins, lantern festivals, ice caves… | Only CC0 and public-domain-mark photos |
| [DeviantArt](https://www.deviantart.com) *(optional)* | Fantasy landscapes, space art, concept art, pixel art | © the artists, credited |

**Square and portrait pictures** from the Met, the Art Institute and APOD (down to 3:4) aren't skipped:
they're shown whole in the middle of the screen, on a soft, darkened, blurred copy of themselves.

A GitHub workflow fetches one picture from each source every night, so a source that changed or
broke shows up as a failed run.

The Smithsonian uses the shared `DEMO_KEY` (about 50 requests a day). For more, add a free
[api.data.gov](https://api.data.gov/signup) key to `config.json` as `"smithsonian_api_key"`.

To change only the display with the menu bar and leave other displays alone (say, a small
status screen), add `"main_display_only": true` to `config.json` and restart the app.

To keep the pictures somewhere else (another drive, say), set `"image_folder"` in `config.json`, start
the app once with `--image-folder "D:\WallpaperRotator"`, or on Windows use **General → Change…**. New
pictures then go to `<folder>/images` and saved ones to `<folder>/Saved`. If the folder can't be reached
(a removed SD card), the app uses its own folder until it's back.

### Optional: DeviantArt
DeviantArt art **belongs to its artists and is not public domain**, so this source is off until you
connect it and always credits the artist. Mature content is excluded, and by default titles naming
AI tools are skipped.

1. Sign in at https://www.deviantart.com/developers and click **Register Application**.
2. Enter a title, and as the **OAuth2 Redirect URI** any `https` URL that isn't on deviantart.com
   (it isn't used). Set **Client type** to **Confidential**. DeviantArt publishes the app as a post
   on your profile. That's normal, so don't delete it.
3. Copy the **client_id** and **client_secret** from https://www.deviantart.com/studio/apps.
4. Paste them into the **DeviantArt** tab of Settings and click **Connect**.

It uses OAuth 2.0 *client credentials*, so there's no browser sign-in. You enter the keys once per
Mac: they're saved in your user folder (readable only by you) and reused on every launch and update,
with no password prompts. They're never put in this repo. To delete them, click **Remove Keys…** on the DeviantArt tab; it asks
first. Clicking Connect with an empty box never deletes anything.

## Keeping it family-friendly
1. **Safe sources and searches.** NASA, US-government nature photos, *featured* Commons photos, and
   museum searches limited to scenery.
2. **Word filters** on titles, descriptions, keywords and categories ([`filter.go`](filter.go)). Art
   gets an extra list (Venus, nymphs, bathers…), and dull or grim pictures (maps, documents, specimens,
   stranded animals, bodies, violence) are skipped.
3. **On-device image check.** Apple's Vision framework looks at every picture before it's shown and
   skips swimwear, skulls, and pictures where people fill much of the frame. Space photos may show
   astronauts. Nothing leaves your Mac. The Android app does the same with Google's ML Kit, which can't
   recognise skulls; Windows has no such check.
4. **Never Show Again** for anything that still slips through.

No filter is perfect. You can also turn every source down except NASA and Wildlife.

## Files
| What | Where |
|---|---|
| Settings | `~/Library/Application Support/WallpaperRotator/config.json` (readable only by you) |
| Recent pictures (up to 35, from the last 24 hours) and history | `~/Library/Application Support/WallpaperRotator/` |
| Log (capped at 2 MB), including why the app quit | `~/Library/Logs/WallpaperRotator.log` |
| DeviantArt secret | `~/Library/Application Support/WallpaperRotator/deviantart-secret` (readable only by you) |

On **Windows** everything is in `%LOCALAPPDATA%\WallpaperRotator`: `config.json`, history, the seen
and banned lists (each saved safely with a `.bak` copy), `deviantart-secret`, `WallpaperRotator.log`
(capped at 2 MB while running) and `crash.log` (the error and stack if the app ever crashes).
Pictures go to `images` there, or to `<folder>\images` if you chose a picture folder; Save to
Pictures copies to `Pictures\Wallpapers` (or `<folder>\Saved`).

On **Android** everything is in the app's private storage and goes when you uninstall it. Pictures you saved stay in
the Gallery, in the album *Wallpaper Rotator*.

Upgrading from the old "Wallpaper Changer" moves your settings, history and DeviantArt secret over
automatically.

## Development
```bash
make test                                       # go vet + unit tests
make check                                      # everything a Mac can check, before pushing
make run                                        # build and run from the project folder
make release                                    # universal app + zip in build/
go run . --once --dry --source Wildlife         # fetch one picture without setting it
go run . --check some.jpg                       # run the on-device image check on a file
```
Checks run on your Mac: `make check` runs the Mac tests, compiles the Mac and Windows apps, and tests and builds the Android
app, all at once. Pushing doesn't start anything on GitHub. The Windows tests need Windows, so before a release start them there
with `gh workflow run ci.yml`; the run also keeps pictures of every Windows window. Work goes straight to `main`; pushing a tag like `v1.12.0` publishes a release with the
zipped Mac app, the Windows program and the Android app; on Mac and Windows **Check for Updates…** then offers it to everyone.

For Android you need the Android SDK (platform 35), its NDK and a JDK 17:
```bash
export ANDROID_HOME=~/Library/Android/sdk
android/build-core.sh                             # the shared Go code, as app/libs/core.aar
cd android && ./gradlew assembleDebug             # the app
./gradlew connectedDebugAndroidTest               # tests, on a connected phone or emulator
```
Releases are signed with a key kept in the repository's secrets (`ANDROID_KEYSTORE_BASE64` and
`ANDROID_KEYSTORE_PASSWORD`). Phones refuse an update signed with any other key.

| File | Role |
|---|---|
| `main.go` | Startup, command-line modes, single-instance handling |
| `app.go` | App state and every action (shared by menu and window), pausing, offline mode |
| `menu.go` | Menu-bar / tray icon menu ([fyne.io/systray](https://github.com/fyne-io/systray)) |
| `recent.go` | Recent Wallpapers grid: picks the last 9, opens them in Preview, puts one back |
| `infobox.go` / `infobox_darwin.m` | Info box: weather, heat.sala.company prices, US market hours / the panel, its click areas and name tags |
| `prayer.go` | Prayer times from the sun's position, and the city, country and flag they're for (`assets/zone.tab` and `iso3166.tab`, from tzdata) |
| `vpn.go` | The shield: follows and switches ExpressVPN with its own `expressvpnctl` (`vpn_darwin.go` and `vpn_windows.go`: where it is and how to run it) |
| `awake_darwin.go` / `awake_windows.go` | Keep Screen On (`caffeinate` / a Windows power request) |
| `update.go` + `update_darwin.go` / `update_windows.go` | Check for Updates: GitHub release, download, replace, restart |
| `os_darwin.go` / `os_windows.go` | Per-OS paths, opening links and files, single-instance lock, menu wording, time zone |
| `tools/check.sh` | What `make check` runs: the Mac, Windows and Android checks, side by side |
| `letterbox.go` | Puts round Earth views on a black screen-shaped canvas |
| `matte.go` | Puts square and portrait art on a blurred copy of itself |
| `secret.go` | DeviantArt secret file (and the one-time move out of the Keychain) |
| `quitlog.go` | Logs why the app quit, and notices a run that ended without quitting |
| `dedupe.go` | Picture fingerprints (from small copies or source previews), so repeats and re-uploads are skipped |
| `fetch.go` | Weighted source choice, per-source cache and back-off, size probe, preview check, downloads, image-check policy |
| `config.go` | Settings, migration, history, seen and banned lists (saves batched, flushed at quit), cache and log housekeeping |
| `sources*.go` | One client per picture source (`sources_more.go`: The Met, Art Institute, APOD, Live Earth, Openverse) |
| `filter.go` | Word filters |
| `platform_darwin.m/.h/.go` | macOS APIs: wallpaper, Spaces, lock/sleep/power/network monitor, login item (`SMAppService`), Keychain, Vision, small image copies (ImageIO) |
| `settings_darwin.m/.h/.go` | Native window (tabs), app menus, Dock menu, alerts, the Recent grid view |
| `android/core/` | What the shared Go code needs on Android, and the functions the app calls |
| `android/app/` | The Android app (Kotlin): live wallpaper, framing per screen, picture check, widget, schedule, guided setup, settings |
| `assets/icon.png` | App icon (`make` builds `AppIcon.icns` from it; `tools/mkresources` the Windows icon) |
| `win32_windows.go` | Win32 and COM bindings (no cgo) |
| `platform_windows.go` | Wallpaper per monitor, lock/display/energy-saver/metered-network monitor, Run-key start at sign-in |
| `ui_windows.go` / `settings_windows.go` / `theme_windows.go` | UI thread and alerts / the window / light, dark and high-contrast theming |
| `cloud.go` | The blurred wallpaper behind the info box on Windows (the Mac's is in `infobox_darwin.m`) |
| `infobox_look.go` / `infobox_move_windows.go` | The info box's place, size and opacity / the frame for moving it on Windows (the Mac's is in `infobox_darwin.m`) |
| `infobox_stats_windows.go` | The info box's PC line: processor, GPU, memory, battery and drives |
| `infobox_windows.go`, `infobox_render_windows.go`, `draw_windows.go` | Info box window, click areas and name tags / its layout / pure-Go drawing (outlines, blur, colour emoji) |
| `flags_windows.go`, `assets/flags/` | Country flags as small pictures, since Windows' emoji font has none |
| `shell_windows.go` | Restart after a crash, Start menu shortcut, tray icon visibility, Settings → Apps entry and uninstall |
| `imaging_windows.go`, `tzmap_windows.go`, `tzdata_windows.go` | Picture decoding and scaling / Windows → IANA time zones / built-in time zone data |

Windows build files: `*_windows.go` (Win32 through `golang.org/x/sys/windows`, no cgo), the info box is
drawn in pure Go (`infobox_render_windows.go`, `draw_windows.go`, colour emoji from Segoe UI Emoji), and
`go run ./tools/mkresources [-version 1.12.0]` rebuilds the icon, manifest and version details
(`rsrc_windows_*.syso`) from `assets/icon.png` and `winres/app.manifest`; releases run it with their own
version. `make windows` builds `build/WallpaperRotator.exe`. `WallpaperRotator.exe --snapshot <folder>`
saves a picture of every tab of the window in light and dark mode (for checking layout changes without
showing the window), and `--once --dry --source <name>` fetches one picture from one source.
On Windows, `go vet` needs `-unsafeptr=false` (Win32 message parameters are pointers in integers).
To profile memory or CPU, start the app with `WR_PPROF=127.0.0.1:6060` set and use
`go tool pprof http://127.0.0.1:6060/debug/pprof/heap` (off unless that variable is set).

More notes: [docs/CONVERSATION.md](docs/CONVERSATION.md) covers the working sessions: November 2026
(the Mac features) and December 2026 (the Windows version, new sources, the reviews, the Android version, prayer times, running out of pictures, the VPN shield, the cloudy box and name tags), with the design
decisions and what was learned; [docs/DESIGN-IDEAS.md](docs/DESIGN-IDEAS.md) lists ideas not built yet.

## Known limitations
- macOS only lets apps set the wallpaper of the **current** Space. Other Spaces get the new picture
  when you switch to them.
- Full-screen app Spaces have no wallpaper.
- The Recent grid and the menu-bar on/off switch reach into fyne.io/systray's internals; a new
  version of that library could break them.
- The US market line knows NYSE holidays and early closes for 2026 and 2027 only.
- Prayer times are for the main city of your time zone; another city, another method or the Hanafi Asr can't be chosen yet.
- **Windows:** the program isn't code-signed, so SmartScreen warns on first start and Smart App
  Control (when on) blocks it outright. Updates are checked against the release's SHA-256 list, which
  guards against damaged downloads but not against someone who controls the GitHub account.
- **Windows:** there's no on-device image check (Apple Vision is Mac-only), so the word filters and
  safe searches are the only content filter.
- **Windows:** the sliders keep a light track in dark mode (Windows has no dark style for them), and
  the info box uses Segoe UI, so titles in scripts it lacks (Chinese, Arabic…) show as boxes.
- **Windows:** Windows doesn't let apps pin themselves to Start; the app adds the Start menu entry and
  you pin it.
- **Android:** tested on an emulator at the Fold 7's screen sizes, not yet on a real Samsung phone.
- **Android:** it isn't in the Play Store, so each update is a download you open and approve yourself.

## License
[MIT](LICENSE). The pictures belong to their sources: public domain or CC0, except DeviantArt art,
which belongs to its artists. Use **Open Image Page** for each picture's credit.
The flags on Windows are from Google's Noto Color Emoji ([details](assets/flags/README.md)); the time zone and country lists are
tzdata's, in the public domain.
