# How the November 2026 features were built

A record of one long working session with Claude (7–30 November 2026): what was asked, what was
built, and what was learned on the way. Releases v1.2.4 to v1.10.0 came out of it. (v1.5.0, Keep
Screen On, and the "keep settings safe across updates" change were made separately.)

## What was asked and built

| Version | Request | What changed |
|---|---|---|
| 1.2.4 | "Stop asking for the DeviantArt key and my password on every update." | The secret moved from the Keychain to a file only you can read (`deviantart-secret`), moved over once automatically. You enter keys once per Mac. |
| 1.3.0 | "Follow Apple's interface rules for desktop and menu-bar apps." | Four-tab window, standard app/File/Edit/Window/Help menus, ⌘, and ⌘0, Dock menu, Show in menu bar / Show in Dock, VoiceOver labels, Escape on Cancel. Notarisation was left out on purpose. |
| 1.3.1 | "Make sure the keys can't be deleted by accident." | **Remove Keys…** asks first; clicking Connect with an empty box never deletes anything. |
| 1.3.2 | "Why isn't it starting?" then "log why it quits." | Every quit is logged with its reason (menu, ⌘Q, logout, which app asked, signals, updates), and a run that ended without quitting (Force Quit, crash, power loss) is noticed at the next start. |
| 1.4.0 | "A 3×3 grid of the last 9 wallpapers in the menu, opening in the real Preview app." | **Recent Wallpapers** grid; click opens Preview with all nine (named by title), ⌥-click puts one back. |
| 1.6.0 | A mock-up of a dark widget: clock, weather, world clocks, month, markets from heat.sala.company. | The **info box**: a panel in the middle of the desktop, above the wallpaper and below windows. Prices from heat's `data.json` and `etfs.json`, weather from Open-Meteo. |
| 1.6.1 | "Give the characters a shadow" and "review it and fix bugs." | Text shadows; no downloads while auto-paused; the price time is heat's build time; weather follows a time-zone change; no "-0°". |
| 1.6.2 | "A better organised menu." | Menu grouped: now showing, changing, recent, what gets picked, on/off options, the app. New **Show Info Box** toggle. |
| 1.6.3 | Picture title in the box, a lighter shade, clickable parts. | Current picture's title and credit at the bottom; shade 50% → 22% with solid text; the time opens Clock, the weather opens Weather, heat.sala.company opens the site. |
| 1.6.3–1.6.5 | Clicking the month should open Smart Cal's drop-down. | 1.6.3 only brought Smart Cal forward (no drop-down); 1.6.4 sent a Finder-style reopen; still unreliable, so 1.6.5 removed it. |
| 1.6.6 | "A large TV emoji linking to video.sala.company and a radio emoji linking to radio.sala.company, between the time and the temperature." | 📺 and 📻 at 46 pt, centred between the time and the weather, each with its own click area. Also fixed: Commons credits showed "&amp;" instead of "&". |
| — | "Update the README, design ideas and our conversation." | The README covers the grouped menu and the info box; `docs/DESIGN-IDEAS.md` and this file were added. |
| 1.6.7 | "The numbers are hard to see; give them an outline or glow." | Every string drawn twice: a dark outline with a soft glow, then solid text. |
| 1.6.8 | "Make the calendar less spaced out." | Tighter calendar, narrower box. |
| 1.6.9 | "Alternate shades for the markets, ticker then price; helps my dyslexia." | Alternating dark and light bands behind each market row. |
| 1.7.0 | "Review the build for efficiency" (explained again "in plain language, numbered"), then "fix all." | Pictures checked from small copies (memory), memory freed after each change, 20,000 remembered pictures and preview fingerprints (fewer wasted downloads), batched file saves, and an info box that redraws only on change and not while the screen is off. |
| 1.7.1 | "It runs on a MacBook Neo; can we make performance better there?" | New pictures are shrunk to just cover the largest display before being set. macOS's wallpaper process held ~490 MB of decoded pictures on the owner's Mac; oversized pictures were the cause. |
| 1.8.0 | "A mini chart for 1 day for each ticker, extremely simple, just a box and line." | A 62×18 box with the day's line in each market row, coloured like the day's change. Data from Yahoo Finance's spark endpoint (one request for crypto over 24 h, one for funds over the session), refreshed with the prices. |
| 1.9.0 | "Have the calendar show 2 months, this month and next; show me first." Picked side by side from two mock-ups, then "add a dotted line grid, vertical and horizontal." | Two months side by side in the calendar's old space (13 pt days, 12 pt weekdays) on a faint dotted grid with a dark edge; the box stays the same size. |
| 1.9.1 | "Critique Wallpaper Rotator; how can it be made better?" then "do 2" (stop wasted downloads). | The log showed 1,227 NASA lookups for wrong-shaped pictures and ~440 full downloads rejected for people filling the frame. NASA's search sizes now drop wrong shapes with no request, and a 500 px preview is checked for shape, repeats and people (Apple Vision) before downloading. |
| 1.9.2 | "Make the about-picture line non-transparent: black letters on a white background, white on black, with a slight Gaussian shadow." | The title and credit sit on a solid rounded tab with a soft shadow. The app measures the wallpaper under that strip: white tab with black letters on bright pictures, black tab with white letters (and a fine light edge) on dark ones. |
| 1.10.0 | "Add these to the ticker list, sourced from heat.sala.company/rates: US 10-year bond rate, euro area 10-year bond rate, and WTI price." | Three more market rows: US10Y and EU10Y from heat's rates.json (US Treasury and ECB AAA 10-year, daily, move in basis points, a month's line) and WTI from energy.json (with a Yahoo `CL=F` day line). The box grew 62 pt to fit ten rows. rates.json is ~220 KB, so it's fetched hourly, not every 10 minutes. |

Each of v1.6.6, v1.7.0, v1.9.0 and v1.9.2 was followed by "update the README, design ideas and our conversation".

## Decisions

- **The info box is a live window, not drawn onto the picture.** A clock baked into a wallpaper is
  wrong a minute later; a window at desktop level redraws each minute and works over every picture.
- **Clicks pass through the box.** Only small invisible windows over the links catch the mouse, so you
  can still click and drag on the desktop.
- **Text solid, background light.** The shade is 22% so the picture shows; the text is fully opaque
  with a dark shadow so it reads on any picture.
- **Off by default for new users,** on for the owner; a checkbox in Settings → General and a menu toggle.
- **Efficiency without changing behaviour.** v1.7.0 kept the one-minute interval (the biggest cost,
  1–5 GB a day) because that's the owner's choice; the fixes only remove waste.
- **Critique from the log, not the code.** The 30 November review counted what the app actually did
  (sources shown, skip reasons) before suggesting anything; the biggest problems, one source winning
  and wasted lookups, only showed up there.
- **Work goes straight to `main`,** and a release is a tag, published only after an explicit OK.

## Lessons

- **fyne.io/systray quits with `[NSApp stop]`, not terminate,** so "will terminate" never fires for the
  app's own Quit. Quit logging had to run after `systray.Run` returns, plus a handler for the quit
  Apple Event to learn who asked.
- **The Keychain asks again whenever the app's signature changes,** which is every update for an app
  that isn't notarised. A 0600 file in Application Support avoids it.
- **JSON `null` crashes Objective-C drawing.** A Go nil slice became `NSNull` and `-count` threw. Fixed
  on both sides: Go sends empty rows, and the drawing code checks types.
- **A window at desktop level sits under Finder's desktop-icon window,** so it can never get clicks.
  Click areas need their own windows just above the icon level, with a barely visible fill (fully
  clear pixels let clicks through).
- **Activating a menu-bar app shows nothing.** Smart Cal needed a Finder-style "reopen" to show its
  panel, and even then it centres the panel when its menu-bar icon is hidden (e.g. behind the notch).
- **Checking a desktop window without seeing the screen:** list windows with
  `CGWindowListCopyWindowInfo`, capture one with `screencapture -l <id>`, and lay that capture over
  the current wallpaper file to judge transparency.
- **Some sources send HTML codes.** Wikimedia Commons credits arrive with codes like `&amp;`.
  Removing tags isn't enough; `stripHTML` now decodes them too, and the info box decodes titles saved
  by older versions.
- **Links may go through a browser picker.** On this Mac, links open in Bumpr (which asks which
  browser to use), so a click is proven by Bumpr or the browser coming to the front, not by a page.
- **A fingerprint must give the same answer at any size.** Sampling single points made a full picture
  and its preview differ by up to 15 of 64 bits; averaging whole areas brings it to 0–3, while
  different pictures stay 16+ apart. Synthetic test pictures need detail across each row, or ties
  make the bits random.
- **Memory list too short = repeat downloads.** The seen list filled in five days, so sources offered
  old pictures again and they were caught only after downloading.
- **`go build .` leaves a binary in the repo folder.** One got committed by accident in v1.7.0's
  work; it's now in `.gitignore`. Build with `make app` or `go build -o /tmp/...`.
- **macOS's wallpaper process pays for big pictures, not the app.** The app's own footprint was 122 MB
  (its 250 MB "RSS" counted shared libraries), while WallpaperImageExtension held 546 MB, mostly
  decoded pictures. Check with `footprint <pid>`.
- **AppKit's screen list needs the main thread.** A test that asked for it from Go hung forever;
  CoreGraphics (`CGGetActiveDisplayList`) answers from any thread.
- **heat.sala.company has daily closes only** (`hist` in `data.json`/`etfs.json`), so intraday lines
  come from Yahoo's unofficial `v7/finance/spark` endpoint. If Yahoo changes it, the charts simply
  disappear; prices are unaffected.
- **Mock up layout changes first.** For the two-month calendar, a quick drawing of both options (side
  by side vs stacked) settled the choice before any code changed.
- **Release check:** after each tag, download the published zip, read its version with PlistBuddy and
  run `codesign --verify --deep`.
- **Vision gives the same answer on a 500 px preview.** Four pictures rejected at full size for people
  scored 89/40/23/22% on their previews against 88/39/24/21% full size; pictures that passed stayed at 0%.
- **NASA's search already has the sizes.** Each result's "canonical" link usually carries the
  original's width and height, so most wrong shapes need no extra request at all.
- **macOS reports a new wallpaper late.** Right after a change, `desktopImageURLForScreen` can still
  name the old picture, so the info box measured the wrong one. Go now passes the file it set.
- **Check a data file's size before polling it.** heat's rates.json is ~220 KB; read every 10 minutes it
  would cost ~32 MB a day for figures that change daily, so the box keeps it for an hour.
