package main

const (
	minInfoSize, maxInfoSize   = 0.6, 1.6
	minInfoAlpha, maxInfoShift = 0.4, 0.5
)

// infoLook is how the box is shown.
type infoLook struct {
	x, y    float64 // its centre's distance from the display's, as a share of the display
	size    float64 // 1 = the usual size
	opacity float64 // 1 = as drawn, less = fainter
}

func (l infoLook) clamped() infoLook {
	if l.size == 0 { // not set
		l.size = 1
	}
	if l.opacity == 0 {
		l.opacity = 1
	}
	l.x, l.y = min(max(l.x, -maxInfoShift), maxInfoShift), min(max(l.y, -maxInfoShift), maxInfoShift)
	l.size, l.opacity = min(max(l.size, minInfoSize), maxInfoSize), min(max(l.opacity, minInfoAlpha), 1)
	return l
}

// lookFrom reads the box's place, size and opacity from the settings.
func lookFrom(c Config) infoLook {
	return infoLook{c.InfoBoxShift, c.InfoBoxShiftY, c.InfoBoxSize, c.InfoBoxOpacity}.clamped()
}
