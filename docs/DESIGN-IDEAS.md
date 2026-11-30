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
to the market rows.

## Fix first

### Stop wasting downloads — done in v1.7.0
About a quarter of downloads were thrown away as repeats. The list of recently seen pictures held
only 2,000 (about five days at one change a minute), so sources offered old pictures again. v1.7.0
remembers 20,000 and fingerprints a small preview (DeviantArt, Commons, Smithsonian) before the full
download. Commons was already filtered by size before downloading. v1.9.1 also runs Apple Vision's
people check on the preview (it gives the same answer as the full picture, within a point or two) and
drops NASA's wrong shapes using sizes from the search, which were 1,227 wasted lookups in two weeks.

### Measure v1.7.0 over a day (S)
Memory dropped from about 507 MB to 195 MB after the update, but the screen was locked soon after, so
it hasn't been measured over a full day of changes. Check memory, and how many downloads are still
thrown away (`skip` lines in the log), after a normal day.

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

- **Configurable (M):** choose the symbols (anything heat.sala.company tracks), the cities, the
  position (centre or a corner), size and opacity.
- **Smart placement (M):** put the box over the calmest part of each picture, so it never covers the
  subject. The app already analyses every picture, so a detail map is cheap.
- **More cards (S–M each):** the next calendar event, prayer times, sunrise and sunset, a heat.sala.company
  headline or a prediction-market figure.
- **sala.company shortcuts (S–M):** choose which sites get an emoji (📺 video, 📻 radio, 🔥 heat,
  🗺 maps…), and show what's on: the station playing on radio.sala.company under 📻, or the latest video
  under 📺.
- **Chart data from heat (S):** if heat.sala.company kept a day of prices per symbol, the mini charts
  wouldn't depend on Yahoo's unofficial endpoint.
- **See the white picture tab on screen (S):** v1.9.2's black tab was checked over seven dark
  wallpapers; the white one (about 1 picture in 5) was only checked by measurement.
- **About this picture (S–M):** click the title for a short description, where it was taken and a link
  to the original.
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
- **New sources (S each):** Unsplash (free key), Rijksmuseum, NASA Astronomy Picture of the Day, Bing's
  daily image, Earth View.
- **Your own pictures (M):** a Photos album or a folder as a source, next to the online ones.

## Desktop and displays

- **A different picture per display (M),** optionally from one theme.
- **Screensaver slideshow (M):** today's favourites as a screensaver.
- **Lock screen (M):** use the current picture there too, where macOS allows it.
- **Global shortcuts (S):** for example ⌃⌥→ Next, ⌃⌥← Previous, ⌃⌥⌫ Never Show Again.

## Sharing and control

- **Copy Image / Share… (S):** AirDrop, Messages, from the menu and window.
- **Shortcuts app actions (M):** Next wallpaper, Pause, Show Info Box, "pictures from this topic", so a
  Focus mode can switch to calm pictures.
- **Phone companion page (L):** a page on go.sala.company showing what's on the Mac's desktop.

## Housekeeping

- **Picture-of-the-day history (M):** a calendar of what was shown each day. History is capped at
  30 pictures today, so the cap would need raising.
- **Cleveland previews (S):** its smallest image is ~850 KB, so it gets no preview check; a resized
  IIIF URL, if it offers one, would fix that.
- **Storage setting (S):** how many past pictures to keep, instead of the fixed 35.
- **Split `settings_darwin.m` (M):** about 900 lines of hand-built window code; one file per tab would
  make changes safer.
- **Notarisation:** needs a paid Apple Developer account; without it, new users see a Gatekeeper
  warning on first open.
