//go:build darwin || windows

package main

import "testing"

func TestVPNPlace(t *testing.T) {
	for in, want := range map[string]string{"turkey": "Turkey", "switzerland-2": "Switzerland 2", "smart": "Smart Location", "": ""} {
		if got := vpnPlace(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestVPNTip(t *testing.T) {
	for in, want := range map[[2]string]string{
		{"on", "Turkey"}: "ExpressVPN is on · Turkey. Click to disconnect",
		{"on", ""}:       "ExpressVPN is on. Click to disconnect",
		{"off", ""}:      "ExpressVPN is off. Click to connect",
		{"missing", ""}:  "ExpressVPN isn't installed. Click to download it",
		{"", ""}:         "",
	} {
		if got := vpnTip(in[0], in[1]); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
