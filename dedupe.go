package main

import (
	"encoding/json"
	"fmt"
	"image"
	"math/bits"
	"os"
	"slices"
	"sync"
	"time"
)

// The same picture is often published more than once (NASA re-posts Hubble
// images under several IDs; artists re-upload; Commons has crops). ID checks
// can't catch that, so each shown picture also gets a perceptual fingerprint.

// dHash is a 64-bit "difference hash": shrink to 9x8 grey cells and record
// whether each cell is brighter than its right neighbour. Resizing,
// recompression and small edits barely change it. Each cell is the average of
// its whole area (sampled at most ~256 points across), so a small preview and
// the full picture give the same fingerprint.
func dHash(img image.Image) uint64 {
	b := img.Bounds()
	const cols, rows = 9, 8
	step := max(1, max(b.Dx(), b.Dy())/256)
	rgba, _ := img.(*image.RGBA)
	var cell [rows][cols]float64
	for r := 0; r < rows; r++ {
		y0, y1 := b.Min.Y+r*b.Dy()/rows, b.Min.Y+(r+1)*b.Dy()/rows
		for c := 0; c < cols; c++ {
			x0, x1 := b.Min.X+c*b.Dx()/cols, b.Min.X+(c+1)*b.Dx()/cols
			var sum float64
			n := 0
			for y := y0; y < y1; y += step {
				for x := x0; x < x1; x += step {
					var rr, gg, bb uint32
					if rgba != nil {
						i := rgba.PixOffset(x, y)
						rr, gg, bb = uint32(rgba.Pix[i]), uint32(rgba.Pix[i+1]), uint32(rgba.Pix[i+2])
					} else {
						rr, gg, bb, _ = img.At(x, y).RGBA()
						rr, gg, bb = rr>>8, gg>>8, bb>>8
					}
					sum += 0.299*float64(rr) + 0.587*float64(gg) + 0.114*float64(bb)
					n++
				}
			}
			if n > 0 {
				cell[r][c] = sum / float64(n)
			}
		}
	}
	var h uint64
	for r := 0; r < rows; r++ {
		for c := 0; c < cols-1; c++ {
			h <<= 1
			if cell[r][c] > cell[r][c+1] {
				h |= 1
			}
		}
	}
	return h
}

// fileHash fingerprints an image file from a small copy (cheap even for very
// large pictures), falling back to a full decode if that isn't available.
func fileHash(path string) (uint64, error) {
	if img, ok := smallImage(path, 256); ok {
		return dHash(img), nil
	}
	f, err := os.Open(path)
	if err != nil {
		return 0, err
	}
	defer f.Close()
	img, _, err := image.Decode(f)
	if err != nil {
		return 0, err
	}
	return dHash(img), nil
}

// sameImageDistance: fingerprints this close (out of 64 bits) are the same picture.
const sameImageDistance = 6

// HashSet remembers fingerprints of shown pictures: the newest limit of them,
// each for keep (0 = for good).
type HashSet struct {
	mu     sync.Mutex
	path   string
	limit  int
	keep   time.Duration
	hashes []look // oldest first
	saver  saveLater
}

type look struct {
	Hash uint64 `json:"h"`
	At   int64  `json:"at"`
}

func loadHashSet(path string, limit int, keep time.Duration) *HashSet {
	s := &HashSet{path: path, limit: limit, keep: keep}
	readJSONFile(path, &s.hashes)
	return s
}

func (s *HashSet) expired(x look) bool {
	return s.keep > 0 && time.Since(time.Unix(x.At, 0)) >= s.keep
}

// Near reports whether a fingerprint within sameImageDistance is remembered.
func (s *HashSet) Near(h uint64) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.hashes {
		if bits.OnesCount64(x.Hash^h) <= sameImageDistance && !s.expired(x) {
			return true
		}
	}
	return false
}

func (s *HashSet) Add(h uint64) { s.addAt(h, time.Now()) }

func (s *HashSet) addAt(h uint64, at time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.hashes = append(slices.DeleteFunc(s.hashes, s.expired), look{h, at.Unix()})
	if len(s.hashes) > s.limit {
		s.hashes = append([]look(nil), s.hashes[len(s.hashes)-s.limit:]...)
	}
	if s.path != "" {
		s.saver.soon(func() {
			s.mu.Lock()
			b, _ := json.Marshal(s.hashes)
			s.mu.Unlock()
			writeFileSafely(s.path, b)
		})
	}
}

// duplicateCheck fingerprints the file, and returns errUnsuitable if it looks like
// a picture in one of the sets: shown lately, or banned.
func duplicateCheck(path string, sets ...*HashSet) (uint64, error) {
	h, err := fileHash(path)
	if err != nil {
		return 0, nil // can't fingerprint it: don't block on that
	}
	for _, s := range sets {
		if s.Near(h) {
			return h, fmt.Errorf("%w: same picture as one shown recently", errUnsuitable)
		}
	}
	return h, nil
}
