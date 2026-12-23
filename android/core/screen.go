package core

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Pictures arrive at the size a phone's screen needs, not at full resolution.

const (
	screenHeight = 2520 // the Fold's cover screen, its taller one
	screenWidth  = 3780 // a 3:2 picture that fills that height

	// phoneMaxDownload refuses the few originals whose server has no smaller copy.
	phoneMaxDownload = 6 << 20
)

// screenSized is a source whose download links ask for screen-sized copies.
type screenSized struct{ Source }

func (s screenSized) Candidates(ctx context.Context) ([]Image, error) {
	imgs, err := s.Source.Candidates(ctx)
	for i := range imgs {
		if urls := imgs[i].urls; urls != nil {
			imgs[i].urls = func(ctx context.Context) ([]string, error) {
				us, err := urls(ctx)
				var out []string
				for _, u := range us {
					if small := screenCopy(u); small != "" {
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
	commonsOriginal = regexp.MustCompile(`^https://upload\.wikimedia\.org/wikipedia/commons/([0-9a-f]/[0-9a-f]{2})/([^/?]+)$`)
)

// screenCopy is the link to a screen-sized copy of a picture, "" if its server
// doesn't make one. The original stays as the second choice, up to phoneMaxDownload.
func screenCopy(u string) string {
	if m := apodOriginal.FindStringSubmatch(u); m != nil {
		return fmt.Sprintf("https://assets.science.nasa.gov/dynamicimage/assets/%s?w=%d&h=%d&fit=clip", m[1], screenWidth, screenHeight)
	}
	if m := commonsOriginal.FindStringSubmatch(u); m != nil { // found through Openverse
		return fmt.Sprintf("https://upload.wikimedia.org/wikipedia/commons/thumb/%s/%s/3840px-%s", m[1], m[2], m[2])
	}
	if p, err := url.Parse(u); err == nil && p.Host == "ids.si.edu" && p.Query().Get("id") != "" {
		id := strings.TrimSuffix(p.Query().Get("id"), ".jpg")
		return "https://ids.si.edu/ids/deliveryService?" + url.Values{"id": {id}, "max": {"3000"}}.Encode()
	}
	return ""
}
