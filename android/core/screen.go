package core

import (
	"context"
	"fmt"
	"image"
	"math/rand/v2"
	"net/url"
	"os"
	"regexp"
	"strings"
)

// Pictures suit a phone: tall or squarish ones first, since a wide photo loses
// two thirds of itself on the cover screen. They arrive at the size a phone's screen needs, not at full resolution.

const (
	screenHeight = 2520 // the Fold's cover screen, its taller one
	screenWidth  = 3780 // a 3:2 picture that fills that height

	// phoneMaxDownload refuses the few originals whose server has no smaller copy.
	phoneMaxDownload = 6 << 20
)

// suitPhone sets the shapes and sizes the shared sources look for.
const desktopMinAspect = 1.25

func suitPhone() {
	minAspect, maxAspect, minSide = 0.45, 1.9, 1080
	openverseAspect = "tall,square"
	maxDownload = phoneMaxDownload
}

// scenic is what a square or tall picture from Commons' featured list must be
// about. That list is mostly people, statues and history in those shapes, some of
// it nude or grim, which the Mac never sees because it takes only wide pictures.
var scenic = regexp.MustCompile(`(?i)\b(landscapes?|seascapes?|mountains?|mount|peaks?|alps|hills?|valleys?|canyons?|gorge|cliffs?|glaciers?|icebergs?|volcano(es)?|lakes?|rivers?|waterfalls?|falls|coast|beach|shore|sea|ocean|bay|islands?|fjords?|deserts?|dunes?|oasis|forests?|woods?|trees?|park|gardens?|flowers?|blossoms?|leaves|leaf|mushrooms?|birds?|eagle|owl|heron|kingfisher|parrot|butterfl(y|ies)|dragonfl(y|ies)|moth|foxe?s?|deer|bears?|cats?|lynx|tiger|lion|leopard|elephants?|squirrel|frogs?|turtles?|fish|jellyfish|whales?|dolphins?|corals?|reef|sunsets?|sunrises?|aurora borealis|northern lights|milky way|moon|stars|nebula|galaxy|comet|planet|earth|from space|satellite|clouds?|storm|lightning|rainbow|snow|lighthouse|bridges?|castle|harbou?r|village|skyline|city view|church|cathedral|abbey|tower|temple|mosque|pagoda|windmill)\b`)

// suits applies scenic to the pictures it's meant for.
func suits(source string, i Image) bool {
	if source != "Wikimedia" || i.Height <= 0 || float64(i.Width)/float64(i.Height) >= desktopMinAspect {
		return true
	}
	return i.Kind != KindArt && scenic.MatchString(i.Title+" | "+i.Desc)
}

// wide: a picture that loses much of itself on both of a folding phone's screens.
// Unknown sizes count as fine.
func wide(i Image) bool {
	return i.Height > 0 && float64(i.Width)/float64(i.Height) > 1.2 && !i.Letterbox
}

// tallFirst drops all but a few of the wide pictures when a search found enough
// others: one wide picture for every two that suit the screens.
func tallFirst(imgs []Image) []Image {
	tall := 0
	for _, i := range imgs {
		if !wide(i) {
			tall++
		}
	}
	room := max(tall/2, 3-tall)
	if tall == 0 {
		return imgs
	}
	var out []Image
	for _, k := range rand.Perm(len(imgs)) {
		if wide(imgs[k]) {
			if room <= 0 {
				continue
			}
			room--
		}
		out = append(out, imgs[k])
	}
	return out
}

// artMaxAspect: a museum piece is shown (nearly) whole, so a wide one would be a
// thin band across a tall screen.
const artMaxAspect = 1.3

// artShape turns down museum pieces too wide for a phone, by their preview if there is one.
func artShape(path, id string) error {
	if frameFor(id) != "matte" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil // the checks after this one say what's wrong
	}
	defer f.Close()
	c, _, err := image.DecodeConfig(f)
	if err == nil && c.Height > 0 && float64(c.Width)/float64(c.Height) > artMaxAspect {
		return fmt.Errorf("%w: %dx%d is too wide for a phone", errUnsuitable, c.Width, c.Height)
	}
	return nil
}

// screenSized is a source whose download links ask for screen-sized copies.
type screenSized struct{ Source }

func (s screenSized) Candidates(ctx context.Context) ([]Image, error) {
	imgs, err := s.Source.Candidates(ctx)
	kept := imgs[:0]
	for _, i := range imgs {
		if suits(s.Name(), i) {
			kept = append(kept, i)
		}
	}
	imgs = tallFirst(kept)
	for i := range imgs {
		w, h := imgs[i].Width, imgs[i].Height
		if urls := imgs[i].urls; urls != nil {
			imgs[i].urls = func(ctx context.Context) ([]string, error) {
				us, err := urls(ctx)
				var out []string
				for _, u := range us {
					if small := screenCopy(u, w, h); small != "" {
						out = append(out, small)
					}
				}
				return append(out, us...), err
			}
		}
	}
	return imgs, err
}

var (
	apodOriginal    = regexp.MustCompile(`^https://assets\.science\.nasa\.gov/content/dam/(science/cds/apod/.+)$`)
	commonsOriginal = regexp.MustCompile(`^https://upload\.wikimedia\.org/wikipedia/commons/([0-9a-f]/[0-9a-f]{2})/([^/?]+)(?:\?.*)?$`)
)

// screenCopy is the link to a screen-sized copy of a picture, "" if its server
// doesn't make one. w and h are the original's size, 0 if unknown. The original stays as the second choice, up to phoneMaxDownload.
func screenCopy(u string, w, h int) string {
	if m := apodOriginal.FindStringSubmatch(u); m != nil {
		return fmt.Sprintf("https://assets.science.nasa.gov/dynamicimage/assets/%s?w=%d&h=%d&fit=clip", m[1], screenWidth, screenHeight)
	}
	if m := commonsOriginal.FindStringSubmatch(u); m != nil {
		size := 3840
		for _, s := range []int{1920, 1280} { // the only smaller widths Commons makes that are of use
			if w > 0 && s*h/w >= 1900 {
				size = s
			}
		}
		if w > 0 && w <= size {
			return "" // it won't enlarge
		}
		return fmt.Sprintf("https://upload.wikimedia.org/wikipedia/commons/thumb/%s/%s/%dpx-%s", m[1], m[2], size, m[2])
	}
	if p, err := url.Parse(u); err == nil && p.Host == "ids.si.edu" && p.Query().Get("id") != "" {
		id := strings.TrimSuffix(p.Query().Get("id"), ".jpg")
		return "https://ids.si.edu/ids/deliveryService?" + url.Values{"id": {id}, "max": {"3000"}}.Encode()
	}
	return ""
}
