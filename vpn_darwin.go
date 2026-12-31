package main

import (
	"io"
	"os/exec"
)

const vpnDownload = "https://www.expressvpn.com/vpn-download/vpn-mac"

var (
	vpnApp  = "/Applications/ExpressVPN.app"
	vpnTool = vpnApp + "/Contents/MacOS/expressvpnctl"
	// vpnOpen starts ExpressVPN in the background if it isn't running; the tool needs it.
	vpnOpen = func() error { return exec.Command("/usr/bin/open", "-g", "-a", vpnApp).Run() }
)

func vpnQuiet(*exec.Cmd) {} // only Windows would open a console window

// startVPNMonitor starts the tool's running report; end ends it. The tool runs under a
// shell that waits on a pipe held by this app and then ends it, so it never outlives the
// app, even after a crash.
func startVPNMonitor() (cmd *exec.Cmd, out io.Reader, end func(), err error) {
	cmd = exec.Command("/bin/sh", "-c", `"$0" monitor connectionstate & p=$!; exec >&-; read -r _; kill $p 2>/dev/null`, vpnTool)
	hold, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, nil, err
	}
	if out, err = cmd.StdoutPipe(); err != nil {
		return nil, nil, nil, err
	}
	if err = cmd.Start(); err != nil {
		return nil, nil, nil, err
	}
	return cmd, out, func() { hold.Close() }, nil
}
