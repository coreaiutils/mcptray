package ui

import mui "github.com/egoist/mygo/ui"

// Spacing scale (base-4). All padding and gaps in internal/ui MUST use these constants.
const (
	space1 float32 = 4  // focus-ring clearance, tight inline gap
	space2 float32 = 8  // control gap, compact pill padding
	space3 float32 = 12 // card padding, card stack gap
	space4 float32 = 16 // page margin, section separation
	space5 float32 = 24 // wide-screen breathing rhythm

	radiusSM float32 = 4
	radiusMD float32 = 8

	contentMaxWidth float32 = 720
	rowMinHeight    float32 = 44
)

// Type scale (4 sizes, 2 weights: regular and bold).
const (
	typeTitle   float32 = 18
	typeHeading float32 = 14
	typeBody    float32 = 12
	typeMeta    float32 = 11
)

// Strictly 5 color tokens per theme mode. Zero gradients.
type palette struct {
	canvas  mui.Color // background canvas & inverted pill text
	surface mui.Color // card & neutral pill fill
	ink     mui.Color // primary text & high-contrast alert pill
	muted   mui.Color // secondary text, metadata, subtle chrome
	accent  mui.Color // primary action, active tab, focus ring
}

var (
	lightPalette = palette{
		canvas:  mui.Hex("#FFFFFF"),
		surface: mui.Hex("#F3F4F6"),
		ink:     mui.Hex("#111827"),
		muted:   mui.Hex("#6B7280"),
		accent:  mui.Hex("#2563EB"),
	}
	darkPalette = palette{
		canvas:  mui.Hex("#18181B"),
		surface: mui.Hex("#222226"),
		ink:     mui.Hex("#F4F4F5"),
		muted:   mui.Hex("#A1A1AA"),
		accent:  mui.Hex("#3B82F6"),
	}
)

func paletteFor(c *mui.Context) palette {
	if c != nil && c.Theme() != nil && c.Theme().Dark {
		return darkPalette
	}
	return lightPalette
}

// pillTone classifies semantic emphasis using only the 5 color tokens.
type pillTone int

const (
	pillNeutral pillTone = iota // canvas bg + muted text
	pillAccent                  // accent bg + high-contrast white text
	pillAlert                   // ink bg + canvas text (high-contrast error/expired)
)

func statusPill(c *mui.Context, label string, tone pillTone) {
	pal := paletteFor(c)
	bg, fg := pal.canvas, pal.muted
	switch tone {
	case pillAccent:
		bg = pal.accent
		if c != nil && c.Theme() != nil && c.Theme().Dark {
			fg = pal.ink
		} else {
			fg = pal.canvas
		}
	case pillAlert:
		bg, fg = pal.ink, pal.canvas
	}
	el := mui.Row(c).
		Background(bg).
		Radius(radiusSM).
		Padding(space1/2, space2).
		AlignItems(mui.Center)
	if tone == pillNeutral {
		el.Border(1, pal.surface)
	}
	el.Children(func() {
		txt := mui.Text(c, label).FontSize(typeMeta).TextColor(fg)
		if tone != pillNeutral {
			txt.Bold()
		}
	})
}
