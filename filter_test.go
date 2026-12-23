package main

import "testing"

func TestIsBlocked(t *testing.T) {
	blocked := []string{
		"Reclining Nude", "Study of a naked figure", "Topless sunbather", "Odalisque",
		"Bathers at Asnières", "erotic scene", "Desnudo", "Autopsy room", "Massacre of the innocents",
		"Écorché cavalier Fragonard Alfort 1", "an écorché of a horse", "(with mummification) of a horse and its rider", "The Flayed Ox", "Egyptian mummies",
		"L'assassinat de l'Archiduc", "a slave tied to a column is flogged",
	}
	for _, s := range blocked {
		if !isBlocked(s) {
			t.Errorf("isBlocked(%q) = false, want true", s)
		}
	}
	fine := []string{
		"Bald eagle over the river", "Saturn's rings", "Sunset at Death Valley", "Nudibranch on a reef",
		"Sussex landscape", "Essex coast", "Middlesex", "The Pacific Ocean", "Breastwork of the old fort",
		"Dissected plateau from orbit", "Scorched forest at dawn", "Severe thunderstorm",
	}
	for _, s := range fine {
		if isBlocked(s) {
			t.Errorf("isBlocked(%q) = true, want false", s)
		}
	}
}

func TestIsBlockedArt(t *testing.T) {
	if !isBlockedArt("The Birth of Venus") || !isBlockedArt("Nymphs and Satyr") {
		t.Error("art list should catch classical nude subjects")
	}
	if isBlockedArt("View of Lake Pepin") {
		t.Error("art list should not block an ordinary landscape")
	}
}

// Photos of Bath, England used to be skipped because "bath" is on the art list.
// The art list now only applies to art categories.
func TestArtCategoryScopesArtList(t *testing.T) {
	photoCats := "Category:Bath Abbey | Category:Featured pictures of England"
	if artCategory.MatchString(photoCats) {
		t.Errorf("photo categories detected as art: %q", photoCats)
	}
	if !artCategory.MatchString("Category:Oil paintings in the Louvre") {
		t.Error("painting category not detected as art")
	}
}

func TestWildlifeReject(t *testing.T) {
	for _, s := range []string{"Map of the refuge", "Biologists tagging a seal", "Stranded whale", "Visitor center parking"} {
		if !wildlifeReject.MatchString(s) {
			t.Errorf("wildlifeReject should match %q", s)
		}
	}
	for _, s := range []string{"Bald eagle in flight", "Grand Prismatic Spring", "Humpback whale breaching"} {
		if wildlifeReject.MatchString(s) {
			t.Errorf("wildlifeReject should not match %q", s)
		}
	}
}

func TestNasaBoring(t *testing.T) {
	for _, s := range []string{"Map of Mimas", "Town Hall meeting", "Clean room assembly", "Award ceremony"} {
		if !nasaBoring.MatchString(s) {
			t.Errorf("nasaBoring should match %q", s)
		}
	}
	for _, s := range []string{"Pillars of Creation", "Aurora over Canada", "Falcon Heavy launch"} {
		if nasaBoring.MatchString(s) {
			t.Errorf("nasaBoring should not match %q", s)
		}
	}
}

func TestCleanTitle(t *testing.T) {
	cases := []struct{ title, desc, want string }{
		{"Anim1019 - Flickr - NOAA Photo Library", "Humpback whale breaching. Photo by NOAA.", "Humpback whale breaching"},
		{"Cave-like features (50401407963)", "", "Cave-like features"},
		{"Tufted Puffin Bogoslof Island", "whatever", "Tufted Puffin Bogoslof Island"},
		{"IMG_2041", "", "IMG_2041"}, // nothing better available
	}
	for _, c := range cases {
		if got := cleanTitle(c.title, c.desc); got != c.want {
			t.Errorf("cleanTitle(%q, %q) = %q, want %q", c.title, c.desc, got, c.want)
		}
	}
}

func TestAIWords(t *testing.T) {
	for _, s := range []string{"Castle (AI art)", "Midjourney landscape", "stable diffusion test"} {
		if !aiWords.MatchString(s) {
			t.Errorf("aiWords should match %q", s)
		}
	}
	for _, s := range []string{"Mountain Air", "Fairytale forest", "Said the raven"} {
		if aiWords.MatchString(s) {
			t.Errorf("aiWords should not match %q", s)
		}
	}
}

func TestWikimediaReject(t *testing.T) {
	if !wikimediaReject("(Map of the complete island of Cuba). LOC 2003623399") {
		t.Error("an old map should be skipped")
	}
	if wikimediaReject("Sunset over the Dolomites", "Category:Featured pictures of mountains") {
		t.Error("a mountain photo should pass")
	}
}

func TestTitleFromDescription(t *testing.T) {
	cases := map[string]string{
		"iss068e050817 (Feb. 9, 2023) --- An agricultural development in Egypt's New Valley Governate near the Sudan border is pictured from the International Space Station as it orbited 258 miles above the eastern Sahara.": "An agricultural development in Egypt's New Valley Governate near the Sudan border is pictured from the…",
		"A humpback whale breaches off Maui. Photo by NOAA.": "A humpback whale breaches off Maui",
		"Short.": "",
	}
	for in, want := range cases {
		if got := titleFromDescription(in); got != want {
			t.Errorf("titleFromDescription(%.30q) = %q, want %q", in, got, want)
		}
	}
	if cleanTitle("Anim1080", "Humpback whale fluke, Alaska.") != "Humpback whale fluke, Alaska" {
		t.Errorf("Anim1080 should take the description: %q", cleanTitle("Anim1080", "Humpback whale fluke, Alaska."))
	}
	if !photoID.MatchString("iss067e176401") || photoID.MatchString("2014 Louisville Supercell") {
		t.Error("photoID")
	}
}

func TestGrimPhoto(t *testing.T) {
	for _, s := range []string{"EF4 damage to a home near Winterset, Iowa", "Wreckage of a fishing boat", "Hurricane aftermath in Florida"} {
		if !isGrimPhoto(s) {
			t.Errorf("%q should be skipped", s)
		}
	}
	for _, s := range []string{"Humpback whale breaching", "Sunset in Lost Horse Valley", "Pont Royal and Louvre"} {
		if isGrimPhoto(s) {
			t.Errorf("%q should pass", s)
		}
	}
}

func TestTitleSkipsDateline(t *testing.T) {
	for in, want := range map[string]string{
		"CAPE CANAVERAL, Fla. -- The United Launch Alliance Atlas V-551 launch vehicle carrying NASA's Juno probe lifts off. Liftoff was at noon.": "The United Launch Alliance Atlas V-551 launch vehicle carrying NASA's Juno probe lifts off",
		"VANDENBERG AIR FORCE BASE, Calif. – A Delta II rocket rises from the pad.":                                                                "A Delta II rocket rises from the pad",
		"Saturn's rings glow in this view from Cassini. More text.":                                                                                "Saturn's rings glow in this view from Cassini",
	} {
		if got := titleFromDescription(in); got != want {
			t.Errorf("titleFromDescription(%.30q…) = %q, want %q", in, got, want)
		}
	}
}
