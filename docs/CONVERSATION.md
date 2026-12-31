# How Wallpaper Rotator was built

Records of the long working sessions with Claude: what was asked, what was built, and what was
learned. The newest comes first: [name tags](#december-2026-name-tags), [a softer picture label](#december-2026-a-softer-picture-label), [a download offer](#december-2026-a-download-offer), [a cloudy box](#december-2026-a-cloudy-box), [a reader button](#december-2026-a-reader-button), [ZEC in the markets](#december-2026-zec-in-the-markets), [a VPN switch](#december-2026-a-vpn-switch), [running out of pictures](#december-2026-running-out-of-pictures), [prayer times](#december-2026-prayer-times), [the GPU bar](#december-2026-the-gpu-bar),
[the missing drive](#december-2026-the-missing-drive-and-a-box-you-can-move), then
[your PC in the info box](#december-2026-your-pc-in-the-info-box),
[the coffee cup](#december-2026-the-coffee-cup) and
[the Android version](#december-2026-the-android-version) of 23 December 2026. Earlier that month came [the Windows version](#december-2026-the-windows-version), and
[a Mac session the same day](#december-2026-windows-features-on-the-mac) brought some of its features
back; [November 2026](#november-2026-the-mac-features) built most of the Mac features.

## December 2026: name tags

31 December 2026, on Mac and Windows; released as v1.26.5.

- **Asked:** "Add a text tag to the icons on the info box similar to examples", with pictures of small black tooltips.
- **Pointing at an icon shows its name at once,** in a small black tag just above it. The user chose the names: VPN off (or where
  it's connected, such as VPN Turkey), Coffee On or Coffee Off, Video, Radio, Heatmap, Reader and News. Mini charts and the prayer row have one too.
- **The apps draw the tag themselves.** macOS shows its own tooltips late, and not for an app that isn't in front, which this one
  never is; on Windows it now matches the Mac.
- **Short names won.** The first tags were sentences ("ExpressVPN is off. Click to connect"), and the longest covered the clock.
- **Checked** with a test copy of the box on the Mac and test pictures from Windows. Nobody has pointed a real mouse at them in the
  released app yet.

## December 2026: a softer picture label

31 December 2026, on Mac and Windows; released as v1.26.5.

- **Asked:** "Remove the white border for the image label, just give it a shadow font and a grey Gaussian blur".
- **The solid tab is gone.** The picture's title and credit are white with the same dark shadow as the rest of the box, on a
  see-through grey patch with a blurred edge.
- **It no longer switches between white and black,** so the code that measured how bright the wallpaper is behind it is gone too.

## December 2026: a download offer

31 December 2026, on Mac and Windows; released as v1.26.4.

- **Asked:** "For the buttons to the right of the time, if this points to an app and it is not installed, the user gets the option to
  download it from GitHub with the latest version". Only the shield points to an app, ExpressVPN, and that isn't on GitHub: the
  other buttons open websites. So: "link to ExpressVPN download link for that".
- **The shield now always shows.** Without ExpressVPN it's grey with a blue arrow, and a click asks before opening ExpressVPN's
  download page for that system. It starts working within half a minute of ExpressVPN being installed.
- **A page, not a file:** ExpressVPN's own page always has the latest version, and nothing is downloaded without the user.

## December 2026: a cloudy box

31 December 2026, on Mac and Windows; released as v1.26.3.

- **Asked:** "Give the info box a slight cloudy background similar to the battery widget to allow the content to be more readable".
- **The box draws the blur itself,** from a small copy of the wallpaper, instead of using the system's frosted material. That keeps
  the picture's colours, looks the same on both systems, and could be previewed over real wallpapers.
- **The shade went from 22% to 30%,** and to 40% without the blur when the wallpaper can't be read.
- **The blur is kept until the picture changes,** so the redraw each minute only places it.
- **Checks moved to the Mac.** "Why is GitHub being used for tests?" Only the Windows tests need it, so pushes no longer start
  anything there: `make check` does the rest locally, and the Windows check is started by hand before a release.

## December 2026: a reader button

31 December 2026, on Mac, Windows and Android; released as v1.26.2.

- **Asked:** "Add https://reader.sala.company/ between heat.sala and news.sala". It's 📖, between 🔥 and 📰, with the same glow.
- **Six emoji, or seven with the VPN shield,** share the space between the time and the weather, so they're drawn a little smaller.
  On Android five icons take the width four had.
- **Found on the way:** the click areas of neighbouring icons overlapped when space was short, so the edge of one could open the
  next. They now sit side by side, and a Windows test checks it.
- **The widget test earned its keep:** at the narrowest compact size the five icons were one pixel too wide.

## December 2026: ZEC in the markets

30 December 2026, on Mac, Windows and Android; released as v1.26.1.

- **Asked:** "Add ZEC right after BTC". heat.sala.company already had it, and the day's line comes from Yahoo like the others'. Its
  mini chart opens Coinbase's ZECUSD on TradingView.
- **The box is one row (27 units) taller** on Mac and Windows. On Android the rows share the widget's height, so each is a little lower.
- **Found on the way:** clicking the US10Y and EU10Y mini charts did nothing, because their TradingView link was never filled in
  when their line came with the yield. Now they open too.

## December 2026: a VPN switch

29 December 2026, on the Mac; released as v1.25.0. Windows followed a day later in v1.26.0.

- **Asked:** "I have ExpressVPN installed, is there a way to turn the VPN on or off from the info box? Give me 10 ways", then "Yes, build
  it" to the first: a shield beside the coffee cup.
- **ExpressVPN 14 has its own command-line tool,** `expressvpnctl`, inside the app. `connect` and `disconnect` switch it, and
  `monitor connectionstate` reports each change, so the shield is right even when the VPN is switched in ExpressVPN.
- **Colour and a badge.** The shield is grey, amber with dots or green with a tick, so it doesn't depend on colour alone. The
  plain emoji is red, which looked like a warning while off.
- **The reporting tool ends with the app,** even after a crash: it runs under a small shell that waits on a pipe the app holds.
- **Not tried yet:** a real connection. Tests use a stand-in for the tool, and only its state was read on the owner's Mac.
- **Windows, 30 December (v1.26.0):** "add the same button for vpn as done in the mac version". ExpressVPN for Windows has the same
  tool, so `vpn.go` is now shared. There the reporting tool ends with the app through a Windows job, and the shield's click
  area got a tooltip, the first in the Windows box. The owner clicked it and it works with the real ExpressVPN.

## December 2026: running out of pictures

29 December 2026, on Mac, Windows and Android; released as v1.24.0.

- **Asked:** "Review wallpaper changer and critique it, how can it be made better", then "do 1 2 3 4 5 8 11, also erase any
  history older than 24 hours, I don't need that".
- **What the log showed.** At one change a minute, the owner's Mac had nearly used the sources up: 1,283 of 1,291 pictures
  were new on 8 December, 28 of 421 on the 28th. The app then said "No internet", which was wrong.
- **Wider searches (1).** NASA has 87 topics instead of 34 and up to 30 pages of each instead of 4; DeviantArt more tags and
  2,500 results instead of 800; Commons also its "Quality images"; the museums and Openverse more subjects. In a trial, over half of
  NASA's results and nine in ten of DeviantArt's were pictures the app had no record of showing the owner.
- **Better repeats (2).** With nothing new, the picture unseen for longest comes back, never one from the last hour. If that
  fails too, the ones on disk take turns.
- **An honest message (3), and no needless failures (4).** Settings now tells "no internet" from "no new pictures". Any
  failure except a full or missing disk falls back to pictures on disk; the Met's empty answers alone had stopped 293 changes.
- **Busy servers (5).** A 5xx or 429 no longer marks a picture as seen.
- **A day of history.** The lists of pictures shown had no dates, so the new version deletes them and starts from the dated
  recent pictures. Bans are kept, now with their fingerprints, which used to share the list that is forgotten.
- **Moving the box on the Mac (8)** works as on Windows: a frame to drag, a corner or scrolling to resize, an Opacity slider, and Reset.
- **Wildlife (11).** Commons turned away 38 of 53 trial searches as "too busy". Reading the agencies' categories still works
  then, so that's the second way in. Searches come back in random order, and pause for 3 minutes when Commons is busy.
- **The release was started too soon.** v1.24.0 was tagged while GitHub's tests were still running, and the Windows ones then failed.
  The release was cancelled before anything was published, and the tag moved to the fix. Wait for all three systems to pass before tagging,
  as v1.24.1 did.
- **Why that test failed:** it chose several pictures within a few milliseconds, and Windows' clock moves in steps of up to 16 ms, so
  they got the same time. The app itself changes pictures at least a minute apart. Tests that order things by time need gaps.
- **Not tried yet:** moving the box by hand in the running app (tests drove the real window code), and a day's mix of pictures.

## December 2026: prayer times

28 and 29 December 2026, on Mac and Windows; released as v1.23.0, the city, country and flag as v1.23.1,
the highlight on the current prayer as v1.23.2, slimmer world clocks as v1.23.3, and a highlight
that is always on as v1.24.1.

- **Asked:** "What can we do to make the wallpaper changer more fun and useful? Give me 20 suggestions", then "do 14 [prayer times],
  add it to the info box, list out 10 format types first". The other 19 are in [the design ideas](DESIGN-IDEAS.md#twenty-ideas-28-december-2026).
- **The look.** Ten layouts were written out as text. The owner chose one row of five, with "the current one" on a Gaussian blur and
  shadows "so they can be seen". "Current" was first taken as the coming prayer, since the sample marked Asr before its time.
- **"We are in Isha prayer time, why is it highlighting Fajr?"** The owner meant the prayer whose time it is. In v1.23.2 the highlight
  moved to that one: Isha until Fajr, and none between sunrise and Dhuhr, when it's no prayer's time. Ask when a word like "current"
  could be read two ways and the sample doesn't settle it.
- **"Be sure current prayer time is highlighted"** (29 December, with a picture from 07:23; v1.24.1). Nothing was lit between
  sunrise and Dhuhr, which looked like a fault. Now one always is: Fajr stays lit until Dhuhr.
- **Worked out, not downloaded** (`prayer.go`). The sun's position gives the times, the time zone's city gives the place (tzdata's
  `zone.tab`, built in), and its country gives the method.
- **Checked against aladhan.com** for seven cities on dates in winter, summer and Ramadan: within a minute. The tests keep those
  times, and also run every place in the list through the year.
- **"How do you check location for the prayer times?"** From the time zone only. That led to "show the country / city in small
  near the prayer time" and "add an emoji flag also near the country". A city named like its country (Kuwait, Singapore) is written once.
- **Windows has no flag emoji** (it shows letters), so the flags are 246 small pictures from Noto Color Emoji, about 350 KB, in
  `assets/flags`. The owner's rule applies: 🇵🇸 stands in for the Israeli flag, which isn't in the app's pictures.
- **The box grows by 64 units** with the row on, and everything below moves down. On Windows the PC line is a window of its own, so
  its place comes from `statsTop()`.
- **"Make the world clock slimmer vertically, reduce it by 30%"** (29 December, v1.23.3). Its strip went from 99 units to 69 by
  taking out empty space; the text kept its size, and the box is that much shorter.
- **"Highlight the prayer time line with a greenish background tint (transparent), also if clicked, go to web page
  rahmahinstitute.com/prayer-times"** (29 December, v1.24.2). A 30% green band runs behind the row and its place, and all of it
  is one click area.
- **An old picture nearly passed for the new one.** A download into a folder that already had files failed, and left the previous
  Windows picture there. Use a new folder for each run.
- **Seen since:** the row and its corrected highlight on the owner's Mac, in screenshots of v1.23.1 and v1.23.2. **Not seen yet:** either on a
  real Windows PC, and v1.23.3 outside test pictures from the Mac and GitHub's Windows machine.

## December 2026: the GPU bar

Also 26 December 2026, on Windows only; released as v1.22.0.

- **Asked:** "Is there a GPU use that can be measured?", "Does it work with AMD Radeon?", then "Add the GPU bar".
- **Where the figure comes from.** Windows keeps a counter for each program and each part of the GPU (3D, copy, video…), for any
  maker's card. The app adds up the programs and shows the busiest part, as Task Manager does. On this PC's Radeon 8060S it agreed
  closely with Windows' own tool for 20 seconds, and a reading costs about 3 ms of processor time.
- **What Windows also lists.** The PC's AI chip (NPU) appears among the GPUs; it has no 3D part, so it's left out.
- **An impossible reading.** One of the first readings said 275%, cause unknown. A jump like that is ignored once, and shown as 100% if it lasts.
- **Fit.** Six or seven figures share the line, so the gaps shrink before the text does.
- **Not tried before the release:** a GPU under heavy load, and cards from NVIDIA or Intel.

## December 2026: the missing drive, and a box you can move

Also 26 December 2026; released as v1.21.0, with the bars' borders in v1.21.1 and cleaner
titles in v1.21.2.

- **Asked:** "Critique the Windows version, how can it be made better, give me 20 points", then "do 1 2 3 4 5 10 12 14".
  The list came from the app's own log, the running app, its code and the settings screens. What's left of it is in
  [the design ideas](DESIGN-IDEAS.md#second-windows-critique-26-december-2026).
- **What the log showed.** On 25 December the picture drive (D:) vanished at 13:20. The app went on downloading pictures it
  couldn't save until it restarted at 16:56, marked each one as seen, and said nothing outside the log.
- **The missing drive (1–4).** The app tries writing to the picture folder before each change, uses its own folder while the
  chosen one is away, and goes back when it returns. A failed save leaves the picture for another day. Repeated
  failures wait longer each time, and the third brings a Windows notification.
- **Titles (10).** "Untitled (landscape with trees)" is now "Landscape with trees". The critique also blamed "VANDENBERG AIR
  FORCE BASE, Calif", but those were from 2 December, before that was fixed: check a log line's date against the fixes since.
- **Moving the box (12).** Clicks pass through the box, so it can't be dragged itself. A frame is laid over it instead, and the
  box follows. Moving slides the finished drawing; only a new size draws it again.
- **The PC line (14)** warns in amber and red, and its drives can be chosen. Then: "make the bars more thick, 1 character size
  tall", so they're as tall as the text above them.
- **"Give the bars a shadow and border to make it more visible" (v1.21.1).** A white border, a soft dark shadow and a dark
  background behind the empty part, checked over a dark and a bright background: a border of one colour alone gets lost on one of them.
- **"It's not updating, fix it."** Nothing was broken. Most of the checks came before v1.21.0 was published, and for up to a
  minute and a half afterwards GitHub's latest-release page still named v1.20.0. Now a release is announced only once that page shows it.
- **"Clean up the leftover codes in titles" (v1.21.2).** The patterns came from the log's own titles: Wikidata markup ("Red Panda
  title QS:P1476,en:…"), library and museum numbers, camera file names, "restored" and "[4K UHD]". All 936 logged titles were
  compared before and after, and 72 changed. Numbers that mean something stay ("NGC 7000", "August 6, 1884", "(2019)"), and so
  does a title that would be left almost empty ("W5 cropped"). A date run together ("20071003") goes. All three apps share it.
- **The content check (5): "Skip the content check."** The plan was YOLOX-Nano (3.7 MB, Apache 2.0) run by Windows' own machine
  learning. It would have caught pictures full of people, but not swimwear or skulls.
- **Not tried by hand before the release:** dragging with the mouse, the Drives menu, and pulling the drive out. The tests
  imitate the drive going and coming back.

## December 2026: your PC in the info box

26 December 2026, on Windows only; released as v1.20.0.

- **Asked:** "I did some widget style set up for my Windows PC but I can't remember the name." It was Rainmeter, with
  five home-made panels (DeskWidgets): clock, weather, drives, top processes and system. Then: "Incorporate that info for
  the Windows version of wallpaper changer only (not the Mac) and then remove Rainmeter."
- **"Have them as part of the info panel, not separate."** The first draft copied the five panels as windows of their own,
  to drag about and switch on and off in a new tab. It was dropped before anyone saw it.
- **"CPU, drive and memory is good enough", then "add battery too."** The box already had the clock and the weather. The
  three-day forecast, network speed and top processes went with Rainmeter.
- **Built:** a line above the footer with CPU, memory, battery (⚡ when plugged in) and up to three drives, each with a bar.
  Clicking opens Task Manager, power settings or the drive.
- **Two speeds, two windows.** The box is redrawn once a minute because its outlines and glow are costly. The new line changes
  every two seconds, so it is a small see-through window lying exactly over its place in the box. The whole app used
  0.23 s of processor time in 25 s.
- **Checked against Rainmeter** on the same screen before removing it: the same battery, memory and free space. The DeskWidgets
  skins stay in their own repository.
- **Look at the installed version first.** The PC had updated itself to v1.19.1 while the source folder there was 33 commits
  behind; building from it would have undone three weeks of work.
- **A window can't be found by an empty title.** PowerShell turns `$null` into "" for a Windows call, so the request to quit
  reached nobody. `[NullString]::Value` works.

## December 2026: the coffee cup

25 December 2026, on Mac and Windows; released as v1.19.0; the empty and steaming cups and the stronger
Windows glow as v1.19.1.

- **Asked:** "Add for the Mac and PC version a coffee cup toggle similar to the Caffeine app that keeps the screen from
  sleeping when pressed, between the time and video.sala.company button."
- **Built:** a ☕ left of 📺 in the info box. It is the existing Keep Screen On option, so the menu and the cup always
  agree and the choice is remembered. On: in colour with an amber glow. Off: the same cup in dark grey.
- **Five emoji need more room than four.** With a long city name they are drawn smaller instead of over the date.
- **"When off, have the coffee cup look empty, when on have it full and steamy."** There is no empty-cup emoji, so each
  system's own cup is edited: the inside is painted over the coffee, and three wisps of steam are drawn over a full one.
- **"Strengthen the white glow on Windows too."** The pictures showed the glow around the icons hidden by their own dark
  outline. It now follows each icon's shape and reaches past the outline, as on the Mac.
- **Seeing the Windows box from a Mac:** the CI run now saves pictures of it, cup on and off, with the window snapshots.

## December 2026: the Android version

One long session on 23 December 2026, from a question to three releases: v1.17.0, v1.18.0 and v1.18.1,
with v1.16.0 tagged but never published. Everything was tested on an emulator set to the Galaxy Z Fold 7's two
screen sizes, not yet on a real Samsung phone.

### What was asked and built

| Version | Request | What changed |
|---|---|---|
| — | "Would it be possible to convert this to an Android app with all the links… that would work on a foldable Samsung Fold 8 and Fold 7? Give me 20 points about that." | An answer, not code: a live wallpaper for the pictures and a home screen widget for the info box. |
| 1.16.0 | "Yes, keep the original Mac and PC version, and have this as a new version, shown on README to download." | The Android app in `android/`: the shared Go code built with gomobile, a live wallpaper framed for each screen, a widget in seven sizes, and ML Kit for the people check. |
| 1.16.0 | "Not save the wallpaper on the Android and fill its limited storage, only the last 5 images"; "I don't want full resolution downloads on the Android." | Five pictures kept (the Mac keeps 30), screen-sized copies asked for, files over 6 MB refused, pictures stored at 2,520 px tall or less. Most changes used 1–2.5 MB of data; the five took about 7 MB. |
| — | "Yes, publish v1.16.0." | The signing key was made and saved. GitHub had no Apple silicon machine free and cancelled the Mac build, twice, so nothing was published. |
| 1.17.0 | "Critique the Android wallpaper changer, how can it be done better?" and "Yes, build them." | Tall and squarish pictures first, crops around what stands out, retries after 2, 5, 15 and 30 minutes, the people check in its own process, an update notice, and a question before "Never show again". |
| 1.18.0 | The same question again, then "Yes, build them." | A guided first run, one main button with the rare ones in a menu, the phone's own colours, Save to Gallery, and paintings that fill more of the cover screen. |
| 1.18.1 | Found while checking v1.18.0. | Grim anatomy and violence added to the shared word list; square and tall featured pictures from Commons must be about nature, places or space. |

### Decisions

- **One set of sources and filters.** The shared Go files are copied into the Android build unchanged; only what touches
  the system was written anew. Where a phone needs something else (shapes, sizes), the shared file has a variable that
  the Android code sets.
- **One picture for both screens.** Tall and squarish pictures suit both of a Fold's screens better than wide ones, so
  choosing those was simpler than keeping two pictures.
- **Say when there's an update, don't install it.** Android asks the user to approve every install from outside a store.
- **Skip what can't be checked.** On the phone a picture whose people check fails isn't shown.
- **Skip v1.16.0** rather than wait for a machine: v1.17.0 held all of it.

### Lessons

- **Render every widget size, not just the one on screen.** The market rows were cut off at four of the first
  sizes; a test now fails on any clipped or shortened text.
- **Run the release build, not only the debug one.** Code shrinking made the release version crash at start
  while the debug version worked.
- **A time without a day can hide old data.** heat.sala.company had stopped updating on 19 December, and the box
  still said "Prices 9:57 AM". The Android widget shows the date once prices aren't from today.
- **The Android signing key matters more than the code.** Phones only accept an update signed with the same key as
  the first install, so it is kept in GitHub's secrets (which can't be read back) and on the Mac, outside the repository; losing it would
  mean uninstalling and starting again.
- **Give heavy models their own process.** The people check left the wallpaper's process at up to 370 MB. In a
  separate process that ends after each change, the app stays near 85 MB.
- **Judge crops by eye, on real pictures.** A sheet of 24 pictures with the old and new crop drawn on each showed the
  first version drifting to the edge on evenly textured ones; a stronger pull to the middle fixed most of them.
- **Open the app as a new user would.** The second critique came from a first run: "No picture yet" above seven equal
  grey buttons. Now it fetches a picture by itself, sets up one step at a time (each step is checked on the phone, so
  doing it another way counts), and has one main button, with the rare ones in a menu.
- **A flayed anatomical figure got through** (an "écorché" from Wikimedia Commons), seen while checking v1.18.0. Its words
  weren't on the block list, and the phone's image check has no label for such things. Accepting new shapes on the phone
  also let in pictures the Mac had only ever skipped for their shape. The shared list now covers these
  words, and square or tall featured pictures must be about nature, places or space. After widening what a source may
  offer, read a list of what newly gets in: this one also held a flogging, an assassination and a nude.
- **GitHub ran short of Apple silicon machines** on 23 December 2026 and cancelled v1.16.0's Mac build twice. v1.16.0
  was skipped; the Mac app is now built on Intel machines, which still makes the universal app.

## December 2026: Windows features on the Mac

The Mac session that ran on from November, picked up on 1–2 December after the Windows version was
merged, on 7 December, and 13–17 December. Releases v1.10.1 and v1.14.0, then the shortcuts and
critique fixes (v1.15.0), the 📰 news link, the emoji glow and an update check that survives GitHub's
rate limit (v1.15.1–v1.15.4), TradingView chart links (v1.15.5, from a parallel session), the 🔥 heat
button (v1.15.6), and fixes from the failing nightly Sources check plus letting square art back in
(v1.15.7).

### What was asked and built

| Version | Request | What changed |
|---|---|---|
| 1.10.1 | "Center the bottom line about the wallpaper, and give it a Gaussian blur around the border." | The picture tab is centred under the box (it still fits its text), and a halo in the tab's own colour, blurred 18 pt, fades its edge into the picture. The fine light edge on the black tab went, since a hard line fought the soft one. |
| — | "I created a PC version… is there anything useful the Mac version can use from the Windows version?" | Most of it was already on the Mac: shared code, and this Mac had updated itself to 1.13.4. The rest was found by looking for the Mac's empty stand-ins in `os_darwin.go` where Windows does something. |
| 1.14.0 | "Yes, do the four." | Now Showing shows up to four lines of the source's description; the Sources tab lists sources resting after errors and until when; the menu-bar icon gets the pause mark (its drawing moved to `icon.go`, shared); the info box follows the Mac's 12/24-hour, date order and °C/°F settings, and the prices time follows the clock setting on both systems. |
| — | "Update repo, design, convo, readme." | This section, the README and the design ideas. |
| — | "Yes, add shortcuts." | ⌃⌥⌘→ / ⌃⌥⌘← from anywhere (Carbon hot keys, so no Accessibility permission), with fallbacks shown in Settings → General, and `--next` / `--previous` for scripts via a distributed notification. `--next` was checked on the running app; a real key press wasn't, since macOS doesn't let scripts send keystrokes. |
| — | "Critique the app, how can it be made better?" | Measured from five days of the log: NASA 57% at "Rarely", DeviantArt 4 pictures at "Very often", 97 pictures titled "CAPE CANAVERAL, Fla", 576 square/portrait rejections, 135 near-identical live Earth views. Memory was fine (184 MB). |
| — | "Fix it all." | New pictures kept before a batch is cut and an exhausted source logged and shown; the Met skips seen works before looking them up; DeviantArt reads 800 results per tag; dateline titles skipped; square and portrait art and APOD on a blurred matte; live Earth views spaced 3 and 6 hours apart; a clearer message when no source has anything new. |
| 1.15.0 | "Yes, publish v1.15.0." | The shortcuts and critique fixes released. The CI run on the last docs commit showed as failed only because GitHub had no Mac runner free; the release itself built fine. |
| 1.15.1 | "Let's add https://news.sala.company/ next to radio.sala.company." | A 📰 after 📻 on both systems. The three emoji are spaced evenly between the time and the weather (80 pt apart, closer when space is short). |
| 1.15.2 | "The cloud icon is too close to the news, move it more to the right; also give video, radio, news an aura glow… to make it look like they can be clicked." | The weather icon sits just left of the temperature instead of being placed by the forecast line's length. On the Mac each emoji gets a white glow that follows its shape (its own shadow in white, blurred 20 pt, drawn three times); Windows gets a soft round glow behind each. |
| 1.15.3 | "On another computer I tried Check for Updates, and it said GitHub said Forbidden, fix it." | GitHub's API allows 60 unsigned requests an hour per internet address, and this network had used them all. When the API refuses, the app now reads the newest tag from where github.com/…/releases/latest redirects, and fetches the zip and SHA256SUMS.txt from their standard download addresses; the checksum check still runs. |
| — | "Is there a link on the README?" | Yes: the download links point at releases/latest, so they always give the newest version. A note on the "Forbidden" fallback was added under Updates. |
| 1.15.4 | "I tried to update the Windows version and got a GitHub 403 error and it did not update, fix it." | The Windows copy predated v1.15.3, so it only asked the API, and this network had used its 60 requests again. Now the releases page is read first and the API only for the "what's new" notes once there is an update; a failed check offers **Open GitHub**. A PC on an older version still needs one manual download. |
| 1.15.5 | "For the info box, if the chart is clicked on, you get sent to a TradingView web page chart of that asset, for example BTC." | Each row's mini chart is a click area (pointing hand, soft highlight, "Open the chart on TradingView") on both systems, opening `tradingview.com/chart/?symbol=…`: BITSTAMP:BTCUSD, OKX:XAUTUSDT, AMEX:SPY/DIA/XSD, NASDAQ:QQQ/AIQ, TVC:US10Y/EU10Y, TVC:USOIL. Only rows that show a chart get one; the symbols live in `tradingViewSymbols` in `infobox.go`, and only TradingView links are opened. |
| 1.15.6 | "Add https://heat.sala.company as a button right between radio and news." | 🔥 between 📻 and 📰, with the same glow, on both systems (heat already had a link on the prices line). The four are spaced evenly and keep 14 pt clear of the weather. |
| 1.15.7 | "Look into" the failed nightly Sources check. | Three causes. APOD: only ~25% of days are usable (of 40 sampled: 22 copyrighted, 6 videos, 2 not on the new site), so 6 tries found none about one night in five; now up to 16 days, 4 at a time. Openverse: whole pages from rawpixel, 1024 px WebP behind .jpg names; excluded in the query. Wildlife: Commons answered "Search is currently too busy" in a reply the app read as no results; now reported and retried once. All 9 sources passed after. |
| 1.15.7 | "Yes, unblock them." | Square and portrait pictures turned away before the matte had been remembered as seen: 1,463 of APOD's ~1,550 usable days, 1,105 Met and 547 Art Institute works. A one-time step at start-up lets them back in (except the recent history); the fingerprint check still stops exact repeats. |
| — | "Update repo, design, convo and readme." | These rows in release order (the TradingView row had said 1.16.0; it shipped as v1.15.5), the README and the design ideas. |

### Decisions

- **Bring over what's missing, not what's different.** Windows-only features whose Mac counterpart
  already exists (Preview as the viewer, macOS starting login items late, dragging an app to the Bin)
  were left out, and so was restart-after-crash, which on the Mac means a launchd agent: persistence
  the owner hasn't asked for.
- **Take only the order of the date from the region.** The box's names stay English; the region's
  own punctuation and characters (年, ،) would clash with them, so only day/month/year order is used.
- **A glow that follows the shape, not a disc.** The first try put a radial gradient behind each
  emoji; at 46 pt they're only ~70 pt apart, so the discs overlapped and read as grey buttons. The
  emoji's own white shadow outlines each one and leaves the gaps clear.
- **Keep the API for the update check, with a fallback.** The API gives the release notes for the
  update dialog; the releases page has no hourly limit but no notes. Trying the API first and falling
  back on any error keeps both.
- **Ask the system for the temperature unit.** Formatting 0 °C with `NSMeasurementFormatter` for the
  current locale comes out in °F when that's the Mac's setting, which covers the locale default and
  the separate Temperature choice in one check.

### Lessons

- **Testing region formats without touching the Mac's settings:** write `AppleLocale` and
  `AppleICUForce24HourTime` into the app's own preferences domain (`defaults write
  com.jamalxcode.wallpaperrotator …`), restart, check, then delete them. Passing `-AppleLocale` on the
  command line doesn't work here: Go's flag parser rejects it and the app exits before starting.
- **The repo has a gofmt check in CI.** A file left with a trailing blank line failed the Mac job;
  run `gofmt -l .` before committing.
- **Cut a list after filtering it, not before.** Both the shared pool (cut to 20) and the Met (10 of
  100) picked first and dropped repeats second, so a source with plenty of new pictures looked empty.
  The silent rest that followed hid it; only counting sources in the log showed it.
- **A shape check is a decision about presentation.** Rejecting square art threw away most of APOD
  and many Met paintings; a blurred matte made them usable with no extra download.
- **Resident memory overstates a Mac app.** RSS was 1.28 GB, but `footprint` showed 184 MB: the rest
  was shared libraries and purgeable graphics buffers.
- **GitHub's API limit is per network, not per app.** 60 unsigned requests an hour are shared by
  every program behind the same address, so one Mac's update check can fail because of something else
  on the network. `curl -sI` on the API shows `x-ratelimit-remaining`.
- **A red CI run isn't always the code.** "The job was not acquired by Runner" means GitHub had no
  machine free; read the run before fixing anything.
- **Check window captures over a background.** `screencapture -l` of the box keeps its transparency,
  so a glow can't be judged until the capture is drawn over a colour or the wallpaper.
- **A rule change needs a look at what the old rule remembered.** The matte made square art
  usable, but the seen list still blocked every square picture rejected before it.
- **An API can fail with a 200.** Commons puts "too busy" in an `error` object; decode it, or a
  failure looks like an empty search.
- **Check the tag before tagging.** v1.15.5 had already been released from another session, so
  `git tag -l` before `git tag -a` caught it; the 🔥 button went out as v1.15.6.
- **A cancelled release can be re-run.** When GitHub has no Mac runner, the Mac job is cancelled and
  nothing is published; `gh run rerun <id> --failed` finishes the same release.
- **A wrapping label set to truncate the tail stays on one line.** For a multi-line description, use
  word wrapping with `truncatesLastVisibleLine`.

## December 2026: the Windows version

One session on 2 December 2026, on a Windows 11 PC (build 26300) with Rainmeter widgets, eight
virtual desktops and a picture drive at D:. Releases v1.11.0 to v1.12.0 came out of it. The owner had
an older PowerShell rotator (`WallpaperRotator`, run by Task Scheduler) that this replaced.

### What was asked and built

| Version | Request | What changed |
|---|---|---|
| 1.11.0 | "Recode WallpaperRotatorMac for Windows." Then "keep the Mac version and have a Windows version", choosing **one repo for both** over a separate repo. | The macOS code was already behind two files (`platform_darwin`, `settings_darwin`), so the port added `*_windows.go` versions of those and moved the other OS-specific bits (paths, `open`, `flock`, the updater install, wording) into `os_darwin.go` / `os_windows.go`. Pure Go Win32, no cgo: tray menu, a tabbed window, wallpaper per monitor, pause on lock / display off / energy saver / metered network, start at sign-in, Keep Screen On, single instance, self-update, and the info box drawn in Go. |
| 1.11.0 | "Where was the old rotator getting its images? Anything we can add?" then "yes". | Five sources from the old script: The Met, Art Institute of Chicago, NASA APOD, Live Earth (GOES-19, EPIC) and Openverse. Bing, Google Earth View and Pixabay were left out (not public domain). |
| 1.11.0 | "For any image storage, save it on D:." | A picture folder setting (`image_folder`, `--image-folder`, General → Change…): downloads in `<folder>\images`, saved ones in `<folder>\Saved`. |
| 1.11.0 | "Push it", "open a PR", "turn on auto-fix", then "merge the PR and tag a release". | Merged as PR #1. A stray map of Cuba led to a "dull pictures" filter for Commons (maps, documents, coins, specimens). |
| 1.11.1 | "The tabs aren't doing anything." | Tab clicks read the notification code as 64-bit; it's a 32-bit UINT. |
| 1.11.2 | "The info box is not showing", "it showed and disappeared", "the app crashed", "world clocks show dashes", then "review the overall code". | Placement reworked twice (see Decisions); a startup crash from two redraws sharing fonts; a position slider to move the box clear of widgets; time zone data built in; `crash.log`; fixes from a first three-reviewer pass. |
| 1.11.3 | "Do a thorough review… I care more about performance, stability, robustness and not crashing", plus "I need the app always present" and "pin it to Start". | Four reviewers read the whole code (shared, sources, Windows, macOS Objective-C) and about 60 findings were checked and fixed: a map-race crash, state files that reset after a crash, freezes after wake, a stuck "locked" state, log growth, wasted requests, about half the info box allocation. Windows restarts the app after a crash or hang; a Start menu shortcut; the tray icon moved out of the overflow. |
| 1.12.0 | "Make the app follow Windows standard in user interface and best practices." | Light/dark/high contrast and accent colour, live; Mica title bar; pivot tabs; checkbox labels readable in dark mode; Ctrl+Tab; Alt shortcuts; the window reopens where it was; tray menu "Open Wallpaper Rotator" … "Exit"; a Settings → Apps entry with Uninstall; version details in the program's Properties. |
| — | "Update the repo with the conversation, changes, README and design decisions." | This section, the README and `docs/DESIGN-IDEAS.md`. |
| — | "Critique the Windows version; how can it be made better?" | Measured on the PC: 180–220 MB and ~2.4 s CPU a minute, mostly from decoding full-size pictures several times per change. The critique is in `docs/DESIGN-IDEAS.md`. |
| — | "Critique the Windows WallpaperRotator" (again). | From the log: no crashes, 85 MB and ~0.9 s CPU a minute after 2¾ hours; NASA 28% of pictures with photo-ID titles ("iss068e050817"); Openverse downloads that were smaller than listed or not pictures. A long pause was the screen being off, as designed. |
| 1.13.4 | "Got stuck on Recent and would not change to another tab… fix it." | The PC's default picture app had been uninstalled, so opening a picture (a Recent tile, or double-clicking Now Showing) brought up "How do you want to open this file?", which kept taking the foreground and swallowed clicks on the tabs. Now the app checks for a working viewer first and otherwise opens the picture in the web browser (or File Explorer). The window is also kept fully on screen when restored to its saved position. |
| — | "Critique the Windows WallpaperRotator" (third time). | From v1.13.2's log: Openverse still downloading WebP files it then couldn't use, a tornado-damage photo, no update check unless asked, 24-hour clock and °C regardless of region, no sign the tray app was paused, downloads competing with sign-in, and nothing about a picture beyond its title. |
| 1.13.3 | "Yes, do 1–7." | Downloads stopped by Content-Type before reading (WebP, GIF, web pages); damage/wreckage/aftermath photos filtered; a quiet weekly update check; the info box follows the Windows region's clock, date order and °F/°C; a pause mark on the tray icon; 45 s wait after sign-in before downloading; descriptions saved from NASA, APOD, Commons, the Met, Cleveland, Smithsonian, Art Institute and Live Earth, shown on Now Showing, and double-clicking the picture opens it full size. |
| 1.13.2 | "Do both" (better titles and source mix; fewer wasted downloads). | Titles from the description when a title is a photo ID (NASA's "iss068e050817 (Feb. 9, 2023) --- …" prefix skipped); weights adjust to the last 20 pictures so one source can't dominate; at most 20 candidates per refill; Openverse probed for its real size and limited to JPEG/PNG; downloads that turn out to be web pages stopped before reading them; HTML stripped from Openverse titles. |
| 1.13.1 | "Make it more efficient with a smaller memory footprint and faster performing." | Profiled the running app (new `WR_PPROF` switch): the info box held ~34 MB of buffers between redraws, freed memory wasn't returned, and preview files went to the SD card. Now live memory 62 → 22 MB, private 181 → 80 MB, CPU ~3.2 → ~0.8 s a minute. |
| 1.13.0 | "Do all recommendations that do not need my explicit input." | WIC decoding at the needed size, once per change (3.6× faster, 8.5× less allocation per change); emoji font unloaded; buffers freed while the box is off; soft memory limit; APOD previews; SHA-256-checked updates; nightly source check and CI window snapshots; resting sources shown; global shortcuts with fallbacks (Win+Alt+arrows were taken on this PC) and `--next` / `--previous`; a Height slider; screen-reader names for picture tiles. |

Along the way the PC needed setting up: Smart App Control was turned off (it blocked every program
built here), the old PowerShell task was disabled, and the app was installed to
`C:\Users\jmw5b\Apps\WallpaperRotator` with start at sign-in.

### Decisions

- **One codebase, two systems.** Shared Go for everything about pictures and the info box's data;
  per-OS files only for what talks to the system. The Mac behaviour stayed the same (checked by a
  go/types pass with stand-ins for the Objective-C parts, then by the Mac CI build).
- **No cgo on Windows.** Win32 and COM through `syscall`, so `go build` works with no C compiler, in
  CI and on any PC. COM calls go through a vtable helper marked `//go:uintptrescapes`.
- **The info box is drawn in pure Go,** not GDI+ or Direct2D: the Mac's outlined, glowing text needs
  blur and dilation that GDI+ lacks, and doing it in Go made it testable as a PNG
  (`TestRenderInfoBox`). Colour emoji come from Segoe UI Emoji's COLR/CPAL tables, read by hand.
- **Where the box lives (third try).** Inside Explorer's wallpaper window (behind the icons, like
  the Mac) failed on this Windows build ("invalid window handle"). A window kept just above the desktop
  by a 1.5 s timer worked but fought Rainmeter and made things sluggish. It's now owned by the
  desktop window, as Rainmeter's skins are, so Windows keeps it above the desktop and below apps.
- **Set the wallpaper the old script's way:** per monitor ID with `IDesktopWallpaper`. The "all
  monitors" nil ID didn't stick on this PC.
- **Resources from our own tool.** `tools/mkresources` writes the icon, manifest and version details
  as a COFF `.syso` in Go, because the PC's Application Control blocked mingw's `windres`.
- **Stability over licence purity.** The owner said copyright isn't critical; performance and not
  crashing are. Public-domain filters stay (and fail closed where cheap, e.g. APOD), but the reviews
  were ranked by crash risk, freezes and growth over days.
- **Look like Windows, not like a Mac port:** Settings-app pivots instead of a tab control, the
  system theme and accent, "Exit" not "Quit", Ctrl+Tab, an Apps-list entry with Uninstall.
- **Reviews by independent readers, every finding checked.** Each review used parallel agents
  given the code, not conclusions; nothing was fixed without reading the code it pointed at.

### Lessons

- **Smart App Control blocks every new unsigned program,** including `go test` binaries, and turning
  it off can't be undone without resetting Windows. Users with it on can't run the unsigned release.
- **Claude's desktop app runs commands in a packaged (MSIX) container.** A program started from there
  writes "AppData" into a private copy Explorer can't see, so its wallpaper silently didn't apply. Start
  test copies through `explorer.exe`. Test copies stopped by a timeout also looked like crashes to the
  person watching.
- **Windows 11 keeps a wallpaper per virtual desktop** (under `Explorer\VirtualDesktops\Desktops\{id}`).
  Stale entries there pointed at a deleted file and showed black.
- **Go on Windows has no time zone files.** With `-trimpath` the toolchain's zoneinfo isn't found and
  a user's PC has none, so `time.LoadLocation` fails. Import `time/tzdata`.
- **`io.MultiWriter` stops at the first writer that fails.** A GUI build has no stderr, so putting
  stderr first meant an empty log.
- **opentype font faces aren't safe to share between goroutines;** two redraws at once crashed with an
  index out of range inside `image/draw`. Serialise drawing.
- **`vector.Rasterizer` can be drawn only once,** and glyph contours need `ClosePath` before the next
  `MoveTo`; otherwise shapes fill their bounding box (round emoji came out square).
- **Win32 struct fields are narrower than they look:** `NMHDR.code` is a 32-bit UINT, so a negative
  notification code never matched a 64-bit constant (tabs did nothing).
- **Passing `uintptr(unsafe.Pointer(&x))` through your own wrapper isn't safe** unless the wrapper is
  `//go:uintptrescapes`: a stack move can leave Windows writing into freed memory.
- **Themed checkboxes draw their text black in dark mode,** whatever WM_CTLCOLOR says; a box plus a
  separate label is the reliable fix.
- **APIs change under you:** the Met retired its v1 search on 2026-10-01, apod.nasa.gov image links now
  redirect to the front page, and the Art Institute's image server needs an `AIC-User-Agent` header.
- **Windows doesn't let programs pin themselves to Start;** an app can only add the Start menu entry.
- **A layout check without a screen:** `--snapshot` renders the window off-screen with
  `PrintWindow(PW_RENDERFULLCONTENT)` for each tab and theme.
- **GitHub's macOS runners can queue for a long time;** one job was cancelled after 15 minutes without
  ever starting and only needed a re-run.

## November 2026: the Mac features

A record of one long working session with Claude (7 November–1 December 2026): what was asked, what
was built, and what was learned on the way. Releases v1.2.4 to v1.10.0 came out of it (it continues
in [Windows features on the Mac](#december-2026-windows-features-on-the-mac)). (v1.5.0, Keep
Screen On, and the "keep settings safe across updates" change were made separately.)

### What was asked and built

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

### Decisions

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

### Lessons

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
