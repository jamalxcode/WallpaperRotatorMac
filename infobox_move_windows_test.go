package main

import (
	"math"
	"testing"
)

func TestPlaceBox(t *testing.T) {
	for _, d := range []struct {
		f RECT
		k float64
	}{{RECT{0, 0, 3840, 2400}, 2.5}, {RECT{0, 0, 1920, 1080}, 1}, {RECT{-1920, 200, 0, 1280}, 1.25}, {RECT{0, 0, 1280, 720}, 1.5}} {
		for _, size := range []float64{0, minInfoSize, 1, maxInfoSize} {
			for _, at := range [][2]float64{{0, 0}, {-0.5, -0.5}, {0.5, 0.5}, {0.1, -0.05}} {
				l := infoLook{x: at[0], y: at[1], size: size}.clamped()
				r, s := placeBox(d.f, d.k, l)
				if r.Left < d.f.Left || r.Top < d.f.Top || r.Right > d.f.Right || r.Bottom > d.f.Bottom {
					t.Errorf("%v %+v: %v is off the display", d.f, l, r)
				}
				if math.Abs(float64(r.W())-ibW*s) > 1 {
					t.Errorf("width %d at scale %v", r.W(), s)
				}
				// Where it is, read back and used again, gives the same place.
				if again, _ := placeBox(d.f, d.k, l.lookAt(d.f, r)); abs32(again.Left-r.Left) > 1 || abs32(again.Top-r.Top) > 1 {
					t.Errorf("%v %+v: %v, then %v", d.f, l, r, again)
				}
			}
		}
	}
}

func abs32(v int32) int32 { return max(v, -v) }

func TestResizedTo(t *testing.T) {
	f, k := RECT{0, 0, 3840, 2400}, 2.5
	l := infoLook{x: -0.1, y: -0.1, size: 0.8, opacity: 1}
	from, _ := placeBox(f, k, l)
	got := resizedTo(f, k, l, from, l.size, from.W()/4, from.H()/4)
	if math.Abs(got.size-1) > 0.01 {
		t.Errorf("a quarter larger: size %v, want 1", got.size)
	}
	r, _ := placeBox(f, k, got)
	if abs32(r.Left-from.Left) > 1 || abs32(r.Top-from.Top) > 1 {
		t.Errorf("the top left corner moved from %v to %v", from, r)
	}
	if got := resizedTo(f, k, l, from, l.size, -from.W(), -from.H()); got.size != minInfoSize {
		t.Errorf("dragged past itself: size %v", got.size)
	}
}

func TestOpacitySteps(t *testing.T) {
	if opacityAt(0) != minInfoAlpha || opacityAt(opacitySteps) != 1 {
		t.Errorf("ends: %v and %v", opacityAt(0), opacityAt(opacitySteps))
	}
	for i := range opacitySteps + 1 {
		if got := opacityStep(opacityAt(i)); got != i {
			t.Errorf("step %d came back as %d", i, got)
		}
	}
	if l := (infoLook{}).clamped(); l.size != 1 || l.opacity != 1 {
		t.Errorf("not set: %+v", l)
	}
}

func TestToggleDrive(t *testing.T) {
	c, d, e := driveSpace{root: `C:\`}, driveSpace{root: `D:\`}, driveSpace{root: `E:\`}
	for _, x := range []struct {
		letters string
		shown   []driveSpace
		letter  string
		want    string
	}{
		{"", []driveSpace{c, d}, "D", "C"},
		{"", []driveSpace{c, d}, "E", "CDE"},
		{"C", []driveSpace{c}, "C", noDrives},
		{noDrives, nil, "D", "D"},
		{"CD", []driveSpace{c}, "E", "CDE"}, // D is unplugged and stays chosen
		{"CDE", []driveSpace{c, d, e}, "C", "DE"},
	} {
		if got := toggleDrive(x.letters, x.shown, x.letter); got != x.want {
			t.Errorf("%q with %q toggled: %q, want %q", x.letters, x.letter, got, x.want)
		}
	}
	if got := listDrives(noDrives, maxDrives); len(got) != 0 {
		t.Errorf("none chosen, but got %v", got)
	}
	if got := listDrives("C", maxDrives); len(got) > 1 {
		t.Errorf("only C chosen, but got %v", got)
	}
}

func TestLevels(t *testing.T) {
	for v, want := range map[float64]level{0: levelOK, 79: levelOK, 80: levelLow, 89: levelLow, 90: levelUrgent, 100: levelUrgent} {
		if got := above(v, 80, 90); got != want {
			t.Errorf("%v%%: level %d, want %d", v, got, want)
		}
	}
	d := pcStats{hasBattery: true, battery: 10}
	if d.cells()[2].level != levelUrgent {
		t.Error("10% battery left is urgent")
	}
}
