package main

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/url"
	"regexp"
	"strings"
)

// Wildlife searches Wikimedia Commons for photos taken by US federal agencies.
// Their work is public domain by law and tagged with a PD-USGov-* template,
// so the license is certain. Searches are steered by a fun subject.
type Wildlife struct{}

func (Wildlife) Name() string { return "Wildlife" }

type agency struct {
	template, category, label string
	subjects                  []string
}

var agencies = []agency{
	{"PD-USGov-FWS", "PD US FWS", "U.S. Fish & Wildlife Service", []string{
		"wolf", "bear", "bald eagle", "owl", "fox", "bison", "elk", "moose", "butterfly", "frog",
		"turtle", "heron", "puffin", "lynx", "hummingbird", "deer", "pelican", "otter", "crane",
		"refuge sunset", "flamingo", "salmon", "mountain goat", "bobcat", "swan", "egret", "hawk", "osprey",
		"duck", "geese", "pronghorn", "caribou", "walrus", "sea otter", "dragonfly", "wetland", "prairie", "wildflower",
	}},
	{"PD-USGov-NPS", "PD US NPS", "National Park Service", []string{
		"canyon", "geyser", "waterfall", "mountain", "sunset", "milky way", "arch", "glacier",
		"lake", "wildflowers", "snow", "cave", "coast", "volcano", "sand dunes", "redwood",
		"night sky", "aurora", "autumn", "hot spring", "sunrise", "cliff", "river", "island", "forest", "desert",
		"cactus", "beach", "meadow", "badlands", "fog", "elk", "bison", "bear", "rainbow", "lighthouse",
	}},
	{"PD-USGov-NOAA", "PD US NOAA", "NOAA", []string{
		"lightning", "aurora", "whale", "dolphin", "coral reef", "jellyfish", "octopus", "iceberg",
		"supercell", "tornado", "hurricane", "sunset", "seal", "shark", "sea turtle", "deep sea",
		"waves", "rainbow", "polar bear", "penguin", "manta", "kelp forest", "clouds", "glacier", "lighthouse",
		"sea lion", "albatross", "starfish", "anemone", "sponge", "sea ice", "storm",
	}},
}

// Photos that are public domain but make poor wallpapers, or could be grim.
var wildlifeReject = regexp.MustCompile(`(?i)\b(maps?|diagrams?|charts?|graphs?|logos?|signs?|poster|brochure|documents?|letters?|specimens?|skulls?|skeletons?|carcass(es)?|necropsy|roadkill|dead|killed|trapped|tagging|banding|biologists?|staff|employees?|volunteers?|meetings?|ceremony|award\w*|visitors? center|offices?|headquarters|portrait|headshot|press|radar|satellite image|model|museum|exhibit\w*|aerial survey|helicopter|boat ramp|parking|restroom|construction|dredg\w*|oil spill|debris|marine debris|entangle\w*|stranded|stranding|movie|film|video|preview|webinar|presentation|loading|landscaping|maintenance|transport(ed|ing)?|visitors?|rangers?|entrance)\b`)

// Some agency and subject pairs have no large photos at all, so up to three
// subjects are tried before the source gives up. When Commons' search is too
// busy, which is often, a stretch of the agency's category is read instead.
func (Wildlife) Candidates(ctx context.Context) ([]Image, error) {
	for try := 0; ; try++ {
		ag := agencies[rand.IntN(len(agencies))]
		out, err := wildlifeSearch(ctx, ag, ag.subjects[rand.IntN(len(ag.subjects))])
		if errors.Is(err, errCommonsBusy) {
			return wildlifeBrowse(ctx)
		}
		if err != nil || len(out) > 0 || try == 2 {
			return out, err
		}
	}
}

func rejectWildlife(texts ...string) bool {
	if isBlocked(texts...) || isGrimPhoto(texts...) {
		return true
	}
	for _, t := range texts {
		if wildlifeReject.MatchString(t) {
			return true
		}
	}
	return false
}

func wildlifeSearch(ctx context.Context, ag agency, subject string) ([]Image, error) {
	out, err := commonsSearch(ctx, "hastemplate:"+ag.template+` filew:>2400 filemime:image/jpeg "`+subject+`"`, ag.label, rejectWildlife)
	return asNature(out), err
}

// browseTries is how many stretches of a category are read, at most, for
// browseEnough pictures: most files there are small, or of people and buildings.
const browseTries, browseEnough = 6, 4

// wildlifeBrowse reads random stretches of the wildlife and parks agencies'
// categories (NOAA's is nearly all satellite charts), keeping what names one of
// the agency's subjects.
func wildlifeBrowse(ctx context.Context) ([]Image, error) {
	ag := agencies[rand.IntN(2)]
	var out []Image
	for i := 0; i < browseTries && len(out) < browseEnough; i++ {
		imgs, err := commonsQuery(ctx, url.Values{
			"generator": {"categorymembers"},
			"gcmtitle":  {"Category:" + ag.category},
			"gcmtype":   {"file"},
			"gcmlimit":  {"50"},
			"gcmsort":   {"sortkey"},
			// The files are sorted by name, nearly all starting with a letter.
			"gcmstartsortkeyprefix": {string(rune('A'+rand.IntN(26))) + string(rune('a'+rand.IntN(26))) + string(rune('a'+rand.IntN(26)))},
		}, ag.label, rejectWildlife)
		if err != nil {
			return asNature(out), err
		}
		for _, img := range imgs {
			if ag.names(img.Title + " " + img.Desc) {
				out = append(out, img)
			}
		}
	}
	return asNature(out), nil
}

// names reports whether text mentions one of the agency's subjects.
func (ag agency) names(text string) bool {
	text = " " + strings.ToLower(text)
	for _, s := range ag.subjects {
		if strings.Contains(text, " "+s) {
			return true
		}
	}
	return false
}

func asNature(imgs []Image) []Image {
	for i := range imgs {
		imgs[i].Kind = KindNature
	}
	return imgs
}
