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

// Strictly 5 color tokens. Zero gradients.
var (
	colCanvas  = mui.Hex("#FFFFFF") // background canvas & inverted pill text
	colSurface = mui.Hex("#F3F4F6") // card & neutral pill fill
	colInk     = mui.Hex("#111827") // primary text & high-contrast alert pill
	colMuted   = mui.Hex("#6B7280") // secondary text, metadata, subtle chrome
	colAccent  = mui.Hex("#2563EB") // primary action, active tab, focus ring
)

// pillTone classifies semantic emphasis using only the 5 color tokens.
type pillTone int

const (
	pillNeutral pillTone = iota // colSurface bg + colMuted text
	pillAccent                  // colAccent bg + colCanvas text (active/healthy emphasis)
	pillAlert                   // colInk bg + colCanvas text (high-contrast error/expired)
)

func statusPill(c *mui.Context, label string, tone pillTone) {
	bg, fg := colCanvas, colMuted
	switch tone {
	case pillAccent:
		bg, fg = colAccent, colCanvas
	case pillAlert:
		bg, fg = colInk, colCanvas
	}
	el := mui.Row(c).
		Background(bg).
		Radius(radiusSM).
		Padding(space1/2, space2).
		AlignItems(mui.Center)
	if tone == pillNeutral {
		el.Border(1, colSurface)
	}
	el.Children(func() {
		txt := mui.Text(c, label).FontSize(typeMeta).TextColor(fg)
		if tone != pillNeutral {
			txt.Bold()
		}
	})
}
