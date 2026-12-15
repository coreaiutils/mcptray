package ui

import (
	"image/png"
	"bytes"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/coreaiutils/mcptray/internal/adapters"
	"github.com/coreaiutils/mcptray/internal/state"
)

func TestTrayIconPNGValid(t *testing.T) {
	for _, goos := range []string{"linux", "darwin"} {
		for _, h := range []state.HealthLevel{state.HealthOK, state.HealthAttention, state.HealthError} {
			raw := trayIconForOS(goos, h, false)
			img, err := png.Decode(bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("trayIconForOS(%s, %s) invalid PNG: %v", goos, h, err)
			}
			b := img.Bounds()
			if b.Dx() != 32 || b.Dy() != 32 {
				t.Fatalf("unexpected icon size %dx%d", b.Dx(), b.Dy())
			}
		}
	}
}

func TestPanelHeadlessTabsAndOnDemandVault(t *testing.T) {
	vaultRefreshCount := 0
	logoutCalled := false

	p := NewPanel(Actions{
		RefreshVault: func() { vaultRefreshCount++ },
		Logout:       func(string) { logoutCalled = true },
	})
	exp := time.Now().Add(30 * time.Minute)
	p.SetSnapshot(state.Snapshot{
		Connections: []adapters.ConnectionStatus{
			{Name: "cloudflare", Kind: "mcp", URL: "https://mcp.cloudflare.com/mcp", AuthType: "oauth2", TokenStatus: "active", ExpiresAt: &exp, ToolCount: 8},
		},
		ActiveLogins: map[string]bool{},
		Daemon:       adapters.DaemonState{Running: true, ReadOnlyRunning: true},
		GatewayStats: &adapters.GatewayStats{TotalCalls: 42, TokensSavedPct: 91.2, P50WallMS: 4.5, P95WallMS: 19.1},
		DaemonLog:    []string{"ready"},
		Secrets:      []adapters.SecretEntry{{Name: "oactl.cloudflare.access_token", Status: "active"}},
		Audit:        []adapters.AuditEntry{{Timestamp: "2026-12-14T22:00:00Z", Action: "set", SecretName: "oactl.cloudflare.access_token", Caller: "cli"}},
	})

	tt := mui.NewTester(p.View, 440, 560)

	if vaultRefreshCount != 0 {
		t.Fatalf("Vault must not load before selecting Vault tab, got %d", vaultRefreshCount)
	}

	// Render Gateway tab
	p.activeTab = 1
	tt.SetSize(440, 560)
	if vaultRefreshCount != 0 {
		t.Fatalf("Vault must not load on Gateway tab, got %d", vaultRefreshCount)
	}

	// Switch to Vault tab -> triggers on-demand RefreshVault once
	p.activeTab = 2
	tt.SetSize(440, 560)
	if vaultRefreshCount != 1 {
		t.Fatalf("expected 1 on-demand RefreshVault on Vault tab, got %d", vaultRefreshCount)
	}

	// Destructive actions must open confirmation dialog instead of executing immediately
	p.askConfirm("Logout cloudflare?", "Confirm", "Logout", func() { p.actions.Logout("cloudflare") })
	tt.SetSize(440, 560)
	if !p.confirmOpen || logoutCalled {
		t.Fatalf("expected confirmation dialog open and logout deferred")
	}
}
