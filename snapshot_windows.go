package main

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

// --snapshot DIR renders every tab of the window, in light and dark, to PNG
// files without showing it on screen (for checking the layout). Developer use.

var snapshotDir string

var forcedTheme string // "light" or "dark" while taking snapshots

var cmdNextFlag, cmdPrevFlag bool

func runPlatformTool() bool {
	if cmdNextFlag || cmdPrevFlag {
		cmd := uintptr(cmdNext)
		if cmdPrevFlag {
			cmd = cmdPrevious
		}
		if !sendCommand(cmd) {
			fmt.Fprintln(os.Stderr, "Wallpaper Rotator isn't running")
		}
		return true
	}
	if uninstall {
		runUninstall()
		return true
	}
	if snapshotDir == "" {
		return false
	}
	if err := takeSnapshots(snapshotDir); err != nil {
		fmt.Fprintln(os.Stderr, "snapshot:", err)
	}
	return true
}

var pPrintWindow = user32.NewProc("PrintWindow")

func takeSnapshots(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	labels := []string{"NASA (space & Earth)", "NASA Astronomy Picture of the Day", "Live Earth (satellite views)",
		"Wildlife & Nature (US parks, NOAA)", "Wikimedia Commons (featured)", "Openverse (CC0 photos)",
		"Cleveland Museum of Art", "Smithsonian American Art", "The Met (paintings)", "Art Institute of Chicago",
		"DeviantArt (needs your keys)"}
	var ivs []string
	for _, m := range intervals {
		ivs = append(ivs, intervalLabel(m))
	}
	uiCall(func() { settingsWin.init(labels, ivs) })
	settingsWin.state = settingsState{title: "Boats at Berck-sur-Mer", credit: "Édouard Manet · Cleveland Museum of Art",
		hasImage: true, canGoBack: true, interval: 1, weights: []int{3, 2, 1, 3, 2, 2, 2, 2, 2, 2, 0},
		login: LoginOn, infoBox: true, prayers: true, infoOpacity: 1, folder: `D:\WallpaperRotator`, customFolder: true,
		note: "Paused: on a metered connection.", daStatus: "Not connected.",
		description: "Manet painted this view of fishing boats at Berck, a seaside town on the Channel coast, in the summer of 1873, working outdoors with quick, loose strokes. The canvas stayed in his studio until his death and was shown in the memorial exhibition of 1884.",
		health:      "Smithsonian American Art: daily DEMO_KEY limit reached (resting until 03:05)"}
	var err error
	for _, theme := range []string{"light", "dark"} {
		forcedTheme = theme
		uiCall(func() {
			sw := settingsWin
			if sw.hwnd == 0 {
				sw.build()
			}
			sw.applyTheme()
			sw.apply()
			pSetWindowPos.Call(uintptr(sw.hwnd), 0, ^uintptr(32000-1), ^uintptr(32000-1), 0, 0, SWP_NOSIZE|SWP_NOZORDER|SWP_NOACTIVATE|SWP_SHOWWINDOW)
			for p := range paneNames {
				sw.selectPane(p)
				pUpdateWindow.Call(uintptr(sw.hwnd))
				if e := saveWindowPNG(sw.hwnd, filepath.Join(dir, fmt.Sprintf("%s-%d-%s.png", theme, p, paneNames[p]))); e != nil {
					err = e
				}
			}
		})
	}
	return err
}

var pUpdateWindow = user32.NewProc("UpdateWindow")

// saveWindowPNG captures a window (title bar included) with PrintWindow.
func saveWindowPNG(h windows.HWND, path string) error {
	r := windowRect(h)
	w, ht := int(r.W()), int(r.H())
	screen, _, _ := pGetDC.Call(0)
	defer pReleaseDC.Call(0, screen)
	mem, _, _ := pCreateCompatibleDC.Call(screen)
	defer pDeleteDC.Call(mem)
	bmi := BITMAPINFOHEADER{Size: 40, Width: int32(w), Height: -int32(ht), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	hb, _, _ := pCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&bmi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hb == 0 {
		return fmt.Errorf("no bitmap")
	}
	defer pDeleteObject.Call(hb)
	old, _, _ := pSelectObject.Call(mem, hb)
	const pwRenderFullContent = 2
	pPrintWindow.Call(uintptr(h), mem, pwRenderFullContent)
	pSelectObject.Call(mem, old)
	src := unsafe.Slice((*byte)(bits), w*ht*4)
	img := image.NewRGBA(image.Rect(0, 0, w, ht))
	for i := 0; i < w*ht*4; i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = src[i+2], src[i+1], src[i], 255
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return png.Encode(f, img)
}
