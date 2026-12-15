package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"runtime"

	"github.com/coreaiutils/mcptray/internal/state"
)

// TrayIconPNG renders a 32x32 PNG tray icon in pure Go.
// On macOS, healthy icons use monochrome black on transparent so AppKit tints them
// automatically for light/dark menu bars (IconIsTemplate: true).
// When health is HealthError, a red indicator dot is drawn in the top-right corner.
func TrayIconPNG(health state.HealthLevel, dark bool) []byte {
	return trayIconForOS(runtime.GOOS, health, dark)
}

func trayIconForOS(goos string, health state.HealthLevel, dark bool) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))

	ink := color.NRGBA{R: 59, G: 130, B: 246, A: 255} // blue on Linux/Windows
	if goos == "darwin" {
		ink = color.NRGBA{A: 255}
		// A colored alert disables AppKit template tinting.
		if health == state.HealthError && dark {
			ink = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		}
	}
	if health == state.HealthAttention && goos != "darwin" {
		ink = color.NRGBA{R: 234, G: 179, B: 8, A: 255} // amber
	}

	// The two plug pins, M and cable share a 3.5 px round stroke.
	segments := [...][4]float64{
		{10, 3, 10, 9}, {22, 3, 22, 9},
		{5, 23, 5, 9}, {5, 9, 9, 9}, {9, 9, 16, 17},
		{16, 17, 23, 9}, {23, 9, 27, 9}, {27, 9, 27, 23},
		{16, 23, 16, 29},
	}
	for y := range 32 {
		for x := range 32 {
			px, py := float64(x)+0.5, float64(y)+0.5
			distance := math.Inf(1)
			for _, s := range segments {
				dx, dy := s[2]-s[0], s[3]-s[1]
				u, v := px-s[0], py-s[1]
				t := min(1, max(0, (u*dx+v*dy)/(dx*dx+dy*dy)))
				distance = min(distance, math.Hypot(u-t*dx, v-t*dy))
			}
			// Fade the outer pixel for smooth diagonals at menu-bar size.
			pixel := ink
			coverage := 1.75 + 0.5 - distance
			if health == state.HealthError {
				// Keep a transparent gap between the alert and the right pin.
				if d := math.Hypot(px-26, py-6); d < 6.25 {
					pixel = color.NRGBA{R: 250, G: 73, B: 73}
					coverage = 5 + 0.5 - d
				}
			}
			pixel.A = uint8(math.Round(255 * min(1, max(0, coverage))))
			img.SetNRGBA(x, y, pixel)
		}
	}

	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
