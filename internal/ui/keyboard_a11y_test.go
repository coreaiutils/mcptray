package ui

import (
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/coreaiutils/mcptray/internal/adapters"
	"github.com/coreaiutils/mcptray/internal/state"
)

func TestKeyboardOnlyFullTraversalAndModals(t *testing.T) {
	hiddenCount := 0
	var (
		refreshAllCalls int
		doctorCalls     int
		vaultLoads      int
		loginTarget     string
		cancelTarget    string
		logoutTarget    string
		exportCalled    bool
		pruneCalled     bool
		revokeTarget    string
	)

	var p *Panel
	p = NewPanel(Actions{
		RefreshAll:   func(bool) { refreshAllCalls++ },
		RefreshVault: func() { vaultLoads++ },
		Doctor:       func() { doctorCalls++ },
		Login: func(conn string) {
			loginTarget = conn
			snap := p.snap
			snap.ActiveLogins = map[string]bool{conn: true}
			p.SetSnapshot(snap)
		},
		CancelLogin: func(conn string) {
			cancelTarget = conn
			snap := p.snap
			snap.ActiveLogins = map[string]bool{}
			p.SetSnapshot(snap)
		},
		RefreshConn:   func(string) {},
		Logout:        func(conn string) { logoutTarget = conn },
		SchemaRefresh: func(string) {},
		ExportMCPGW:   func() { exportCalled = true },
		RevokeSecret:  func(name string) { revokeTarget = name },
		PruneSecrets:  func() { pruneCalled = true },
		Hide:          func() { hiddenCount++ },
		Quit:          func() {},
	})

	exp := time.Now().Add(30 * time.Minute)
	p.SetSnapshot(state.Snapshot{
		Connections: []adapters.ConnectionStatus{
			{Name: "cloudflare", Kind: "mcp", URL: "https://mcp.cloudflare.com/mcp", AuthType: "oauth2", TokenStatus: "active", ExpiresAt: &exp, ToolCount: 8},
			{Name: "whatsapp", Kind: "mcp", URL: "http://100.121.245.0:8090/mcp", AuthType: "none", ToolCount: 12},
			{Name: "stripe", Kind: "openapi", URL: "https://api.stripe.com", AuthType: "oauth2", TokenStatus: "active", ExpiresAt: &exp, ToolCount: 40},
		},
		ActiveLogins: map[string]bool{},
		Daemon:       adapters.DaemonState{Running: true, ReadOnlyRunning: true},
		GatewayStats: &adapters.GatewayStats{TotalCalls: 42, TokensSavedPct: 91.2, P50WallMS: 4.5, P95WallMS: 19.1},
		DaemonLog:    []string{"line1", "line2", "line3"},
		Secrets: []adapters.SecretEntry{
			{Name: "oactl.cloudflare.access_token", Status: "active"},
			{Name: "old_expired_key", Status: "expired"},
		},
		Audit: []adapters.AuditEntry{
			{Timestamp: "2026-12-14T22:00:00Z", Action: "set", SecretName: "oactl.cloudflare.access_token", Caller: "cli"},
		},
	})

	tt := mui.NewTester(p.View, 440, 560)

	// 1. Header controls have distinct accessible labels and activate via Enter.
	tt.Key(0, mui.KeyTab)
	if !tt.Focused("Refresh all") {
		t.Fatalf("Tab 1 should focus 'Refresh all'")
	}
	tt.Key(0, mui.KeyEnter)
	if refreshAllCalls != 1 {
		t.Fatalf("Enter on 'Refresh all' expected 1 call, got %d", refreshAllCalls)
	}

	tt.Key(0, mui.KeyTab)
	if !tt.Focused("Run doctor checks") {
		t.Fatalf("Tab 2 should focus 'Run doctor checks'")
	}
	tt.Key(0, mui.KeyEnter)
	if doctorCalls != 1 {
		t.Fatalf("Enter on 'Run doctor checks' expected 1 call, got %d", doctorCalls)
	}

	// 2. Connections tab: Login -> Cancel Login keeps focus on the same stable button!
	tt.Key(0, mui.KeyTab) // Tabs ("Connections")
	if !tt.Focused("Connections") {
		t.Fatalf("Tab 3 should focus 'Connections' tab")
	}
	tt.Key(0, mui.KeyTab) // "Login cloudflare"
	if !tt.Focused("Login cloudflare") {
		t.Fatalf("Tab 4 should focus 'Login cloudflare'")
	}
	tt.Key(0, mui.KeyEnter)
	if loginTarget != "cloudflare" {
		t.Fatalf("expected Login cloudflare, got %q", loginTarget)
	}
	if !tt.Focused("Cancel login for cloudflare") {
		t.Fatalf("focus disappeared when Login transitioned to Cancel Login")
	}
	tt.Key(0, mui.KeyEnter)
	if cancelTarget != "cloudflare" {
		t.Fatalf("expected CancelLogin cloudflare, got %q", cancelTarget)
	}
	if !tt.Focused("Login cloudflare") {
		t.Fatalf("focus disappeared when Cancel Login transitioned back to Login")
	}

	// 3. Logout modal: opens safely focused on Cancel (not destructive Logout!),
	// traps Tab inside modal, Escape closes modal WITHOUT hiding window, and Tab->Enter submits.
	tt.Key(0, mui.KeyTab) // Refresh token for cloudflare
	if !tt.Focused("Refresh token for cloudflare") {
		t.Fatalf("expected focus on 'Refresh token for cloudflare'")
	}
	tt.Key(0, mui.KeyTab) // Logout cloudflare
	if !tt.Focused("Logout cloudflare") {
		t.Fatalf("expected focus on 'Logout cloudflare'")
	}
	tt.Key(0, mui.KeyEnter) // opens confirmation modal
	if !p.confirmOpen {
		t.Fatalf("expected Logout confirmation modal open")
	}
	if !tt.Focused("Cancel") {
		t.Fatalf("destructive modal must open focused on safe 'Cancel' button, not destructive action")
	}
	// Cmd+W while modal is open must NOT hide the window.
	tt.Key(mui.Cmd, mui.KeyW)
	if hiddenCount != 0 || !p.confirmOpen {
		t.Fatalf("Cmd+W must not hide window while modal is open (hidden=%d open=%v)", hiddenCount, p.confirmOpen)
	}
	// Escape closes modal without hiding window and restores focus.
	tt.Key(0, mui.KeyEscape)
	if p.confirmOpen || hiddenCount != 0 {
		t.Fatalf("Escape should close modal without hiding window (open=%v hidden=%d)", p.confirmOpen, hiddenCount)
	}
	if !tt.Focused("Logout cloudflare") {
		t.Fatalf("focus should return to 'Logout cloudflare' after cancelling modal")
	}
	// Re-open modal, Tab to destructive 'Logout', submit with Enter.
	tt.Key(0, mui.KeyEnter)
	tt.Key(0, mui.KeyTab)
	tt.Key(0, mui.KeyEnter)
	if logoutTarget != "cloudflare" || p.confirmOpen {
		t.Fatalf("expected Logout modal submit for cloudflare (target=%q open=%v)", logoutTarget, p.confirmOpen)
	}

	// 4. Tab down to Export -> mcpgw (verifying visible scroll + unclipped focus ring) and submit.
	foundExport := false
	for range 20 {
		tt.Key(0, mui.KeyTab)
		if tt.Focused("Export connections to mcpgw") {
			foundExport = true
			r, ok := tt.Find("Export -> mcpgw")
			if !ok || r.Y < 0 || r.Y+r.H > 560 {
				t.Fatalf("Export button focused off-screen: found=%v rect=%+v", ok, r)
			}
			tt.Key(0, mui.KeyEnter)
			break
		}
	}
	if !foundExport || !exportCalled {
		t.Fatalf("failed to focus/submit Export via keyboard (found=%v called=%v)", foundExport, exportCalled)
	}

	// 5. Switch to Gateway tab via keyboard and verify daemon.log is focusable/scrollable!
	for range 10 {
		tt.Key(0, mui.KeyTab)
		if tt.Focused("Connections") {
			break
		}
	}
	tt.Key(0, mui.KeyRight)
	if p.activeTab != 1 {
		t.Fatalf("ArrowRight from Connections should switch to Gateway tab (got %d)", p.activeTab)
	}
	tt.Key(0, mui.KeyTab)
	if !tt.Focused("Gateway daemon log") {
		t.Fatalf("Gateway tab must expose keyboard-focusable 'Gateway daemon log'")
	}

	// 6. Switch to Vault tab via keyboard, verify on-demand load, submit Prune & Revoke modals, and focus Audit log!
	for range 10 {
		tt.Key(0, mui.KeyTab)
		if tt.Focused("Gateway") {
			break
		}
	}
	tt.Key(0, mui.KeyRight)
	if p.activeTab != 2 || vaultLoads != 1 {
		t.Fatalf("ArrowRight to Vault should activate tab 2 and trigger 1 on-demand load (tab=%d loads=%d)", p.activeTab, vaultLoads)
	}
	tt.Key(0, mui.KeyTab)
	if !tt.Focused("Prune expired secrets") {
		t.Fatalf("Tab 1 on Vault should focus 'Prune expired secrets'")
	}
	tt.Key(0, mui.KeyEnter) // open Prune modal (Cancel focused)
	tt.Key(0, mui.KeyTab)   // move to Prune destructive button
	tt.Key(0, mui.KeyEnter) // submit
	if !pruneCalled {
		t.Fatalf("expected Prune modal submission via keyboard")
	}

	tt.Key(0, mui.KeyTab)
	if !tt.Focused("Revoke secret oactl.cloudflare.access_token") {
		t.Fatalf("next Tab on Vault should focus 'Revoke secret oactl.cloudflare.access_token'")
	}
	tt.Key(0, mui.KeyEnter) // open Revoke modal (Cancel focused)
	tt.Key(0, mui.KeyTab)   // move to Revoke destructive button
	tt.Key(0, mui.KeyEnter) // submit
	if revokeTarget != "oactl.cloudflare.access_token" {
		t.Fatalf("expected Revoke modal submission for oactl.cloudflare.access_token, got %q", revokeTarget)
	}

	tt.Key(0, mui.KeyTab)
	if !tt.Focused("Vault audit log") {
		t.Fatalf("Vault tab must expose keyboard-focusable 'Vault audit log'")
	}
}
