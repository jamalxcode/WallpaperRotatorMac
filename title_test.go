package main

import "testing"

// Titles as the sources gave them, most from the log of December 2026.
func TestStripCodes(t *testing.T) {
	for in, want := range map[string]string{
		"Red Panda title QS:P1476,en:'Red Panda ' label QS:Len,'Red Panda '":                      "Red Panda",
		"title QS:P1476,en:\"Fisherman's Wharf\"":                                                 "Fisherman's Wharf",
		"label QS:Len,'Snow Leopard '":                                                            "Snow Leopard",
		"Göpelschachtanlage Naturschutzgebiet Staatsbruch Lehesten IMGP7124 5 DxO Sharp denoised": "Göpelschachtanlage Naturschutzgebiet Staatsbruch Lehesten",
		"3 orders proceeding to Versailles, May 1789 LCCN2007685769-restored":                     "3 orders proceeding to Versailles, May 1789",
		`"A mother! How odd!" - Gordon Ross. LCCN2011648850-restored`:                             `"A mother! How odd!" - Gordon Ross`,
		"(Map of the complete island of Cuba). LOC 2003623399":                                    "(Map of the complete island of Cuba)",
		`"Wind Mountain" Columbia R - NARA - 102278851 (page 1)`:                                  `"Wind Mountain" Columbia R`,
		"A Boeing B-52H Stratofortress in flight over the Persian Gulf (190521-F-XN348-9173)":     "A Boeing B-52H Stratofortress in flight over the Persian Gulf",
		"Earthset (art002e009288)":                                                                "Earthset",
		"Snow leopard (1985510)":                                                                  "Snow leopard",
		"20080406165033!V-22 Osprey refueling edit1":                                              "V-22 Osprey refueling",
		"Yellowstone National Park YELL3990":                                                      "Yellowstone National Park",
		"Juvenile Western Pond Turtle (3)":                                                        "Juvenile Western Pond Turtle",
		"Steampunk character design sheet… 263462bc 2K":                                           "Steampunk character design sheet",
		"[AI][4K] Barren Mountains":                                                               "Barren Mountains",
		"Sanctuary Above the Clouds [4K UHD]":                                                     "Sanctuary Above the Clouds",
		"Mountainous Lake Wallpaper 4K (8K available)":                                            "Mountainous Lake",
		"Celestial Convergence Horizon - 4K Wallpaper":                                            "Celestial Convergence Horizon",
		"concept_urban":                                        "concept urban",
		"Chailli:  End of a Storm":                             "Chailli: End of a Storm",
		"American Falls (titel op object), RP-F-F11138":        "American Falls",
		"Saltzmann, Unsre Kriegsflotte - restored, borderless": "Saltzmann, Unsre Kriegsflotte",

		// These mean something and stay.
		"A long description cut at a word…":        "A long description cut at a word…",
		"thousand shapes (2019)":                   "thousand shapes (2019)",
		"Edwin Booth's Boat House, August 6, 1884": "Edwin Booth's Boat House, August 6, 1884",
		"ROBOT - HSe 2104":                         "ROBOT - HSe 2104",
		"NGC 7000":                                 "NGC 7000",
		"The Pelican Nebula, IC 5070":              "The Pelican Nebula, IC 5070",
		"The Temple Restored":                      "The Temple Restored",
		"A Clean, Well-Lighted Facade":             "A Clean, Well-Lighted Facade",
		"Apollo 11":                                "Apollo 11",
		"W5 cropped":                               "W5 cropped", // too little would be left
		"2104":                                     "2104",
		"":                                         "",
	} {
		if got := stripCodes(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
	if got := betterTitle("ComfyUI temp lbipj 00027", "by EverydayCars", ""); got != "Untitled, by EverydayCars" {
		t.Errorf("an AI program's file name: %q", got)
	}
}
