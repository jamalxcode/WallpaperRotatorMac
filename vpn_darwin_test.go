package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeVPN stands in for ExpressVPN's tool: its state is a file, and connecting needs the app "running".
func fakeVPN(t *testing.T) (dir string) {
	dir = t.TempDir()
	tool := filepath.Join(dir, "tool with space")
	script := `#!/bin/sh
cd "$(dirname "$0")"
case "$1 $2" in
"get connectionstate") cat state;;
"get region") echo united-arab-emirates;;
"connect ") [ -f running ] || { echo "not running" >&2; exit 1; }; echo Connected > state;;
"disconnect ") echo Disconnected > state;;
"monitor connectionstate") echo $$ > pid; last=; while :; do s=$(cat state); [ "$s" = "$last" ] || echo "$s"; last=$s; sleep 0.05; done;;
esac
`
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	writeState(t, dir, "Disconnected")
	oldTool, oldOpen := vpnTool, vpnOpen
	t.Cleanup(func() { vpnTool, vpnOpen = oldTool, oldOpen })
	vpnTool = tool
	vpnOpen = func() error { return os.WriteFile(filepath.Join(dir, "running"), nil, 0o644) }
	return dir
}

func writeState(t *testing.T, dir, s string) {
	t.Helper()
	tmp := filepath.Join(dir, "new")
	if err := os.WriteFile(tmp, []byte(s+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, "state")); err != nil {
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
	writeState(t, dir, "Connecting") // a click while connecting gives up
	if err := toggleVPN(show); err != nil {
		t.Fatal(err)
	}
	if got, _ := vpnNow(); got != "off" {
		t.Errorf("after stopping: %q", got)
	}
	if got := strings.Join(seen, " "); got != "connecting disconnecting connecting disconnecting" {
		t.Errorf("shown: %s", got)
	}
	writeState(t, dir, "Something new")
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
			writeState(t, dir, step[0])
		}
		select {
		case got := <-seen:
			if got != step[1] {
				t.Errorf("%s: shown %q, want %q", step[0], got, step[1])
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: nothing shown", step[0])
		}
	}
	pid, _ := os.ReadFile(filepath.Join(dir, "pid"))
	close(stop)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("still watching after the box was turned off")
	}
	if alive(strings.TrimSpace(string(pid))) {
		t.Error("the tool is still running")
	}
}

// alive waits a moment for a process to end.
func alive(pid string) bool {
	for i := 0; i < 40; i++ {
		if exec.Command("/bin/kill", "-0", pid).Run() != nil {
			return false
		}
		time.Sleep(50 * time.Millisecond)
	}
	return true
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
