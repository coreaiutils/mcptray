package ui

import (
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/coreaiutils/mcptray/internal/adapters"
	"github.com/coreaiutils/mcptray/internal/state"
)

func sampleScreenshotSnapshot(now time.Time) state.Snapshot {
	exp30m := now.Add(28 * time.Minute)
	exp45m := now.Add(45 * time.Minute)
	expired := now.Add(-15 * time.Minute)

	return state.Snapshot{
		Connections: []adapters.ConnectionStatus{
			{
				Name:        "cloudflare",
				Kind:        "mcp",
				URL:         "https://mcp.cloudflare.com/mcp",
				AuthType:    "oauth2",
				TokenStatus: "active",
				ExpiresAt:   &exp30m,
				Scopes:      []string{"workers:read", "dns:edit"},
				ToolCount:   12,
			},
			{
				Name:        "linear",
				Kind:        "mcp",
				URL:         "https://mcp.linear.app/mcp",
				AuthType:    "oauth2",
				TokenStatus: "expired",
				ExpiresAt:   &expired,
				ToolCount:   9,
			},
			{
				Name:        "stripe",
				Kind:        "openapi",
				URL:         "https://api.stripe.com",
				AuthType:    "oauth2",
				TokenStatus: "active",
				ExpiresAt:   &exp45m,
				ToolCount:   40,
			},
		},
		ActiveLogins: map[string]bool{},
		Daemon: adapters.DaemonState{
			Running:         true,
			ReadOnlyRunning: true,
		},
		GatewayDoctor: &adapters.GatewayDoctor{
			Servers:       4,
			ManifestValid: true,
		},
		GatewayStats: &adapters.GatewayStats{
			TotalCalls:     142,
			TokensSavedPct: 94.0,
			P50WallMS:      4.2,
			P95WallMS:      22.0,
		},
		DaemonLog: []string{
			"2026-12-14T22:10:01Z INFO daemon ready socket=~/.mcp_gateway/daemon.sock",
			"2026-12-14T22:12:44Z INFO search_tools query=cloudflare hits=12 wall_ms=1.8",
			"2026-12-14T22:12:45Z INFO execute upstream=cloudflare tool=list_workers wall_ms=42.1",
			"2026-12-14T22:14:09Z INFO execute upstream=stripe tool=list_invoices wall_ms=61.4",
		},
		VaultLoaded: true,
		Secrets: []adapters.SecretEntry{
			{Name: "oactl.cloudflare.access_token", Status: "active"},
			{Name: "oactl.cloudflare.refresh_token", Status: "active"},
			{Name: "oactl.linear.access_token", Status: "expired"},
		},
		Audit: []adapters.AuditEntry{
			{Timestamp: "2026-12-14T22:00:00Z", Action: "set", SecretName: "oactl.cloudflare.access_token", Caller: "oactl"},
			{Timestamp: "2026-12-14T22:01:12Z", Action: "exec_inject", SecretName: "oactl.cloudflare.access_token", Caller: "mcpgw"},
			{Timestamp: "2026-12-14T22:14:09Z", Action: "exec_inject", SecretName: "oactl.stripe.access_token", Caller: "mcpgw"},
		},
	}
}

func renderTriptych(dark bool) *image.RGBA {
	fixedNow := time.Date(2026, 12, 14, 22, 15, 0, 0, time.UTC)
	snap := sampleScreenshotSnapshot(fixedNow)

	const (
		panelW = 440
		panelH = 580
		scale  = 2
	)

	panels := make([]*image.RGBA, 3)
	for tab := range 3 {
		p := NewPanel(Actions{
			RefreshAll:    func(bool) {},
			RefreshVault:  func() {},
			Doctor:        func() {},
			Login:         func(string) {},
			CancelLogin:   func(string) {},
			RefreshConn:   func(string) {},
			Logout:        func(string) {},
			SchemaRefresh: func(string) {},
			ExportMCPGW:   func() {},
			RevokeSecret:  func(string) {},
			PruneSecrets:  func() {},
			Hide:          func() {},
			Quit:          func() {},
		})
		p.now = func() time.Time { return fixedNow }
		p.activeTab = tab
		p.vaultSeen = true
		p.SetSnapshot(snap)

		tt := mui.NewTester(p.View, panelW, panelH)
		tt.SetScale(scale)
		tt.SetDark(dark)
		tt.Frame()
		panels[tab] = tt.Image()
	}

	pw := panels[0].Bounds().Dx()
	ph := panels[0].Bounds().Dy()
	pad := 24 * scale
	gap := 20 * scale
	border := 1 * scale

	totalW := pad*2 + pw*3 + gap*2
	totalH := pad*2 + ph

	out := image.NewRGBA(image.Rect(0, 0, totalW, totalH))
	bg := color.RGBA{R: 0xE5, G: 0xE7, B: 0xEB, A: 0xFF}
	frame := color.RGBA{R: 0xD1, G: 0xD5, B: 0xDB, A: 0xFF}
	if dark {
		bg = color.RGBA{R: 0x09, G: 0x09, B: 0x0B, A: 0xFF}
		frame = color.RGBA{R: 0x27, G: 0x27, B: 0x2A, A: 0xFF}
	}
	draw.Draw(out, out.Bounds(), &image.Uniform{C: bg}, image.Point{}, draw.Src)

	for i, img := range panels {
		x := pad + i*(pw+gap)
		y := pad
		borderRect := image.Rect(x-border, y-border, x+pw+border, y+ph+border)
		draw.Draw(out, borderRect, &image.Uniform{C: frame}, image.Point{}, draw.Src)
		dst := image.Rect(x, y, x+pw, y+ph)
		draw.Draw(out, dst, img, img.Bounds().Min, draw.Src)
	}

	return out
}

func TestRenderLightAndDarkScreenshots(t *testing.T) {
	light := renderTriptych(false)
	dark := renderTriptych(true)

	if light.Bounds().Empty() || dark.Bounds().Empty() {
		t.Fatalf("expected non-empty light and dark renders")
	}

	if os.Getenv("MCPTRAY_UPDATE_SCREENSHOTS") != "1" {
		return
	}

	outDir := filepath.Join("..", "..", "docs", "assets")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", outDir, err)
	}

	writePNG := func(name string, img image.Image) {
		t.Helper()
		f, err := os.Create(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatalf("encode %s: %v", name, err)
		}
	}

	writePNG("mcptray-ui-light.png", light)
	writePNG("mcptray-ui-dark.png", dark)
}

func TestPanelFollowsSystemAppearance(t *testing.T) {
	panel := NewPanel(Actions{})
	tt := mui.NewTester(panel.View, 440, 560)
	for _, dark := range []bool{false, true, false} {
		tt.SetDark(dark)
		tt.Frame()
		// Sample the panel margin, outside the native controls.
		pixel := tt.Image().RGBAAt(8, 8)
		if (pixel.R < 128) != dark || pixel.A != 255 {
			t.Fatalf("dark=%v: unexpected panel background %v", dark, pixel)
		}
	}
}
