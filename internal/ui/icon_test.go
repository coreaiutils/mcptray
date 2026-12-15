package ui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/coreaiutils/mcptray/internal/state"
)

func TestConnectorIcon(t *testing.T) {
	for _, health := range []state.HealthLevel{state.HealthOK, state.HealthAttention, state.HealthError} {
		img, err := png.Decode(bytes.NewReader(trayIconForOS("darwin", health, false)))
		if err != nil {
			t.Fatal(err)
		}
		// Left pin, both legs, middle joint and cable.
		for _, p := range []image.Point{{10, 3}, {5, 22}, {26, 22}, {16, 16}, {16, 28}} {
			if got := color.NRGBAModel.Convert(img.At(p.X, p.Y)); got != (color.NRGBA{A: 255}) {
				t.Errorf("health %v: connector at %v: %v", health, p, got)
			}
		}
		for _, p := range []image.Point{{0, 0}, {16, 4}, {16, 20}, {10, 22}} {
			if _, _, _, a := img.At(p.X, p.Y).RGBA(); a != 0 {
				t.Errorf("health %v: expected clear space at %v", health, p)
			}
		}
		r, g, b, a := img.At(26, 6).RGBA()
		if health == state.HealthError {
			if r <= g || r <= b || a != 65535 {
				t.Error("missing red alert")
			}
		} else if a != 0 {
			t.Error("unexpected alert")
		}
	}
}

func TestDarkAlertIcon(t *testing.T) {
	img, err := png.Decode(bytes.NewReader(trayIconForOS("darwin", state.HealthError, true)))
	if err != nil {
		t.Fatal(err)
	}
	if got := color.NRGBAModel.Convert(img.At(10, 3)); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Errorf("dark alert pin: %v", got)
	}
	r, g, b, _ := img.At(26, 6).RGBA()
	if r <= g || r <= b {
		t.Error("missing red alert")
	}
}
