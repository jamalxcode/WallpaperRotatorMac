package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

// The tests' own program stands in for ExpressVPN's tool when FAKE_VPN is set: its state
// is a file in that folder, and connecting needs the app "running".
func init() {
	dir := os.Getenv("FAKE_VPN")
	if dir == "" || len(os.Args) < 2 {
		return
	}
	read := func() string { b, _ := os.ReadFile(filepath.Join(dir, "state")); return string(b) }
	write := func(f, s string) { _ = os.WriteFile(filepath.Join(dir, f), []byte(s), 0o644) }
	switch strings.Join(os.Args[1:], " ") {
	case "get connectionstate":
		fmt.Println(read())
	case "get region":
		fmt.Println("united-arab-emirates")
	case "connect":
		if _, err := os.Stat(filepath.Join(dir, "running")); err != nil {
			os.Exit(1)
		}
		write("state", "Connected")
	case "disconnect":
		write("state", "Disconnected")
	case "monitor connectionstate":
		write("pid", strconv.Itoa(os.Getpid()))
		for last := ""; ; time.Sleep(20 * time.Millisecond) {
			if s := read(); s != last && s != "" { // empty: caught while being written
				fmt.Println(s)
				last = s
			}
		}
	}
	os.Exit(0)
}

func fakeVPN(t *testing.T) (dir string) {
	dir = t.TempDir()
	setVPNState(t, dir, "Disconnected")
	oldTool, oldOpen := vpnTool, vpnOpen
	t.Cleanup(func() { vpnTool, vpnOpen = oldTool, oldOpen })
	vpnTool, _ = os.Executable()
	vpnOpen = func() error { return os.WriteFile(filepath.Join(dir, "running"), nil, 0o644) }
	t.Setenv("FAKE_VPN", dir)
	return dir
}

func setVPNState(t *testing.T, dir, s string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "state"), []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestToggleVPN(t *testing.T) {
	dir := fakeVPN(t)
	var seen []string
	show := func(s, _ string) { seen = append(seen, s) }
	for _, want := range []string{"on", "off", "on"} { // the first time, the app has to be started too
		if err := toggleVPN(show); err != nil {
			t.Fatal(err)
		}
		if got, place := vpnNow(); got != want || (place == "United Arab Emirates") != (want == "on") {
			t.Errorf("state %q in %q, want %q", got, place, want)
		}
	}
	setVPNState(t, dir, "Connecting") // a click while connecting gives up
	if err := toggleVPN(show); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(seen, " "); got != "connecting disconnecting connecting disconnecting" {
		t.Errorf("shown: %s", got)
	}
	setVPNState(t, dir, "Something new")
	if err := toggleVPN(show); err == nil {
		t.Error("an unknown state should change nothing")
	}
}

// TestWatchVPN: the shield follows changes made elsewhere, and the tool ends with the box.
func TestWatchVPN(t *testing.T) {
	dir := fakeVPN(t)
	stop, seen, done := make(chan struct{}), make(chan string, 20), make(chan bool)
	go func() {
		watchVPN(stop, func(s, place string) { seen <- strings.TrimSpace(s + " " + place) })
		close(done)
	}()
	for _, step := range [][2]string{{"", "off"}, {"Connecting", "connecting"}, {"Connected", "on United Arab Emirates"}, {"Disconnected", "off"}} {
		if step[0] != "" {
			setVPNState(t, dir, step[0])
		}
		select {
		case got := <-seen:
			if got != step[1] {
				t.Errorf("%s: shown %q, want %q", step[0], got, step[1])
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("%s: nothing shown", step[0])
		}
	}
	b, _ := os.ReadFile(filepath.Join(dir, "pid"))
	pid, _ := strconv.Atoi(string(b))
	tool, err := windows.OpenProcess(windows.SYNCHRONIZE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer windows.CloseHandle(tool)
	close(stop)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still watching after the box was turned off")
	}
	if ev, _ := windows.WaitForSingleObject(tool, 2000); ev != windows.WAIT_OBJECT_0 {
		t.Error("the tool is still running")
	}
}

// TestVPNShield: the shield is left of the cup unless its state is unknown, green while on, amber
// while connecting, and has a blue badge when ExpressVPN isn't installed. Set INFOBOX_VPN_PNG to a path like shield-%s.png to look at each state.
func TestVPNShield(t *testing.T) {
	colour := func(state string) (r, g, b int) {
		share := 0.5 // the left half, clear of the badge
		if state == "missing" {
			share = 1
		}
		d := infoData{City: "KUWAIT", Temp: "21°C", Range: "17° / 26° · Clear", Icon: "sun.max", VPN: state, VPNPlace: "Turkey"}
		img, links := renderInfoBox(d, 1.25, time.Date(2026, 12, 2, 9, 41, 0, 0, time.Local), nil)
		if p := os.Getenv("INFOBOX_VPN_PNG"); p != "" {
			savePNG(img, fmt.Sprintf(p, "vpn"+state))
		}
		var shield, cup *linkRect
		for i := range links {
			switch links[i].kind {
			case linkVPN:
				shield = &links[i]
			case linkAwake:
				cup = &links[i]
			}
		}
		if state == "" {
			if shield != nil {
				t.Error("a shield without a state")
			}
			return
		}
		if shield == nil || shield.x >= cup.x || shield.tip != vpnTip(state, "Turkey") {
			t.Fatalf("shield %+v, cup %+v", shield, cup)
		}
		for y := int(shield.y * 1.25); y < int((shield.y+shield.h)*1.25); y++ {
			for x := int(shield.x * 1.25); x < int((shield.x+shield.w*share)*1.25); x++ {
				c := img.RGBAAt(x, y)
				r, g, b = r+int(c.R), g+int(c.G), b+int(c.B)
			}
		}
		return r, g, b
	}
	colour("")
	_, _, plain := colour("off")
	if r, _, b := colour("missing"); b <= r || b == plain {
		t.Errorf("missing has no blue badge: red %d, blue %d", r, b)
	}
	if r, g, b := colour("on"); g < r*5/4 || g < b*5/4 {
		t.Errorf("on isn't green: %d %d %d", r, g, b)
	}
	if r, g, b := colour("connecting"); r <= g || g < b*5/4 {
		t.Errorf("connecting isn't amber: %d %d %d", r, g, b)
	}
	if r, g, b := colour("off"); max(r, g, b)*20 > min(r, g, b)*23 {
		t.Errorf("off isn't grey: %d %d %d", r, g, b)
	}
}

// TestVPNMissing: without ExpressVPN the shield offers it, and once it's installed it shows the connection.
func TestVPNMissing(t *testing.T) {
	fakeVPN(t)
	tool := vpnTool
	vpnTool += " (not there)"
	if vpnInstalled() {
		t.Error("found a tool that isn't there")
	}
	stop, seen := make(chan struct{}), make(chan string, 20)
	go watchVPN(stop, func(s, _ string) { seen <- s })
	select {
	case got := <-seen:
		if got != "missing" {
			t.Errorf("shown %q, want missing", got)
		}
	case <-time.After(5 * time.Second):
		t.Error("nothing shown")
	}
	close(stop)
	vpnTool = tool
	if !vpnInstalled() {
		t.Error("didn't find the tool")
	}
}
