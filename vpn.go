//go:build darwin || windows

package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
	"unicode"
)

// The info box's shield turns ExpressVPN on and off with ExpressVPN's own command-line
// tool. Without ExpressVPN it offers its download page instead. vpn_darwin.go and vpn_windows.go
// know where the tool is (vpnTool), where to download ExpressVPN (vpnDownload), how to start ExpressVPN (vpnOpen) and how to run the
// tool so it ends with this app (startVPNMonitor).

const (
	vpnRetry   = 30 * time.Second // looking again for the tool, or for its answers
	vpnTimeout = 20 * time.Second // for one command, and for ExpressVPN to start
)

func init() { infoVPN = watchVPN }

func vpnInstalled() bool {
	_, err := os.Stat(vpnTool)
	return err == nil
}

// vpnShown is how the shield looks in one of the tool's connection states.
func vpnShown(state string) string {
	switch state {
	case "Connected":
		return "on"
	case "Disconnected":
		return "off"
	case "Connecting", "Reconnecting", "DisconnectingToReconnect", "Interrupted":
		return "connecting"
	case "Disconnecting":
		return "disconnecting"
	}
	return ""
}

// watchVPN keeps the shield right until stop is closed, also when the VPN is switched in
// ExpressVPN itself.
func watchVPN(stop chan struct{}, show func(state, place string)) {
	for {
		if vpnInstalled() {
			if err := followVPN(stop, show); err != nil {
				log.Print("expressvpn: ", err)
			}
		}
		select {
		case <-stop:
			return
		default:
		}
		if vpnInstalled() {
			show("", "") // not answering
		} else {
			show("missing", "")
		}
		select {
		case <-stop:
			return
		case <-time.After(vpnRetry):
		}
	}
}

// followVPN reads the tool's running report of the connection until it ends or stop is
// closed.
func followVPN(stop chan struct{}, show func(state, place string)) error {
	cmd, out, end, err := startVPNMonitor()
	if err != nil {
		return err
	}
	ended := make(chan struct{})
	go func() {
		select {
		case <-stop:
		case <-ended:
		}
		end()
	}()
	lines := bufio.NewScanner(out)
	for lines.Scan() {
		state, place := vpnLook(strings.TrimSpace(lines.Text()))
		select {
		case <-stop:
		default:
			show(state, place)
		}
	}
	close(ended)
	_ = cmd.Wait()
	return lines.Err()
}

func vpnRun(args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), vpnTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, vpnTool, args...)
	vpnQuiet(cmd)
	out, err := cmd.CombinedOutput()
	s := strings.TrimSpace(string(out))
	if err != nil {
		return "", fmt.Errorf("%s: %w (%s)", args[0], err, s)
	}
	return s, nil
}

// vpnTip is what pointing at the shield says.
func vpnTip(state, place string) string {
	switch state {
	case "":
		return ""
	case "missing":
		return "ExpressVPN isn't installed. Click to download it"
	case "off":
		return "ExpressVPN is off. Click to connect"
	case "connecting":
		return "ExpressVPN is connecting. Click to stop"
	case "disconnecting":
		return "ExpressVPN is disconnecting"
	}
	if place != "" {
		place = " · " + place
	}
	return "ExpressVPN is on" + place + ". Click to disconnect"
}

// vpnPlace makes "united-arab-emirates" "United Arab Emirates".
func vpnPlace(region string) string {
	if region == "smart" {
		return "Smart Location"
	}
	words := strings.Fields(strings.ReplaceAll(region, "-", " "))
	for i, w := range words {
		r := []rune(w)
		r[0] = unicode.ToUpper(r[0])
		words[i] = string(r)
	}
	return strings.Join(words, " ")
}

var vpnSwitching sync.Mutex // one click at a time

// ToggleVPN is a click on the info box's shield: connect when the VPN is off, else
// disconnect (which also gives up on a connection being made). Without ExpressVPN it
// offers the download page.
func (a *App) ToggleVPN() {
	if !vpnSwitching.TryLock() {
		return
	}
	if !vpnInstalled() {
		defer vpnSwitching.Unlock()
		theInfoBox.setVPN("missing", "")
		offerVPN()
		return
	}
	err := toggleVPN(theInfoBox.setVPN)
	vpnSwitching.Unlock()
	if err != nil {
		log.Print("expressvpn: ", err)
	} else {
		time.Sleep(2 * time.Second) // the connection's own report comes first
	}
	// In case it failed, or nothing changed after all: show how things really are.
	theInfoBox.setVPN(vpnNow())
}

func offerVPN() {
	if alert("Download ExpressVPN?", "The shield turns ExpressVPN on and off, but its app (version 14 or later) isn't on this computer.\n\n"+
		"ExpressVPN's website has the latest version. It needs a subscription. Once it's installed, the shield starts working "+
		"within half a minute.", "Open Download Page", "Not Now") == 1 {
		openURL(vpnDownload)
	}
}

// vpnNow asks how the connection is.
func vpnNow() (state, place string) {
	now, err := vpnRun("get", "connectionstate")
	if err != nil {
		return "off", ""
	}
	return vpnLook(now)
}

func vpnLook(now string) (state, place string) {
	if state = vpnShown(now); state == "on" {
		region, _ := vpnRun("get", "region")
		place = vpnPlace(region)
	}
	return state, place
}

func toggleVPN(show func(state, place string)) error {
	// Asked now rather than taken from the box, so a click never does the opposite of what it should.
	now, err := vpnRun("get", "connectionstate")
	switch state := vpnShown(now); {
	case state == "disconnecting":
		return nil
	case state == "on" || state == "connecting":
		show("disconnecting", "")
		_, err = vpnRun("disconnect")
		return err
	case state == "" && err == nil:
		return fmt.Errorf("unknown state %q", now)
	}
	show("connecting", "")
	if _, err = vpnRun("connect"); err == nil {
		return nil
	}
	// ExpressVPN may not be running: start it, and try until it's ready.
	if e := vpnOpen(); e != nil {
		return e
	}
	for end := time.Now().Add(vpnTimeout); err != nil && time.Now().Before(end); {
		time.Sleep(time.Second)
		_, err = vpnRun("connect")
	}
	return err
}
