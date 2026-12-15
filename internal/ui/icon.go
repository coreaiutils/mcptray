package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"runtime"

	"github.com/coreaiutils/mcptray/internal/state"
)

// TrayIconPNG renders a 32x32 PNG tray icon in pure Go.
// On macOS, healthy icons use monochrome black on transparent so AppKit tints them
// automatically for light/dark menu bars (IconIsTemplate: true).
// When health is HealthError, a red indicator dot is drawn in the top-right corner.
func TrayIconPNG(health state.HealthLevel) []byte {
	return trayIconForOS(runtime.GOOS, health)
}

func trayIconForOS(goos string, health state.HealthLevel) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 32, 32))

	ink := color.NRGBA{R: 59, G: 130, B: 246, A: 255} // blue on Linux/Windows
	if goos == "darwin" {
		ink = color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	}
	if health == state.HealthAttention && goos != "darwin" {
		ink = color.NRGBA{R: 234, G: 179, B: 8, A: 255} // amber
	}

	// Draw three interlocked rings / hub symbol representing opq + oactl + mcpgw.
	for y := range 32 {
		for x := range 32 {
			dx, dy := float64(x)-15.5, float64(y)-15.5
			d := dx*dx + dy*dy
			if (d <= 12.5*12.5 && d >= 9.0*9.0) || d <= 4.0*4.0 {
				img.Set(x, y, ink)
			}
		}
	}

	// Alert dot in top-right corner when action is required.
	if health == state.HealthError {
		dot := color.NRGBA{R: 220, G: 38, B: 38, A: 255}
		for y := 2; y <= 11; y++ {
			for x := 20; x <= 29; x++ {
				dx, dy := float64(x)-24.5, float64(y)-6.5
				if dx*dx+dy*dy <= 4.5*4.5 {
					img.Set(x, y, dot)
				}
			}
		}
	}

	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}
