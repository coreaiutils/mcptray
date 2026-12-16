package ui

import (
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/coreaiutils/mcptray/internal/state"
)

// Actions wires UI button clicks back to the controller without coupling UI to exec/OS calls.
type Actions struct {
	RefreshAll    func(includeVault bool)
	RefreshVault  func()
	Doctor        func()
	Login         func(conn string)
	CancelLogin   func(conn string)
	RefreshConn   func(conn string)
	Logout        func(conn string)
	SchemaRefresh func(conn string)
	ExportMCPGW   func()
	RevokeSecret  func(name string)
	PruneSecrets  func()
	Hide          func()
	Quit          func()
}

// Panel holds main-thread UI state for the unified mcptray flyout/window.
type Panel struct {
	actions   Actions
	now       func() time.Time
	snap      state.Snapshot
	activeTab int
	vaultSeen bool

	confirmOpen   bool
	confirmTitle  string
	confirmMsg    string
	confirmAction string
	confirmFn     func()
}

// NewPanel creates a Panel bound to actions.
func NewPanel(actions Actions) *Panel {
	return &Panel{
		actions: actions,
		now:     time.Now,
		snap:    state.Snapshot{ActiveLogins: map[string]bool{}},
	}
}

// SetSnapshot updates the rendered snapshot (MUST be called on the main thread).
func (p *Panel) SetSnapshot(s state.Snapshot) {
	p.snap = s
}

// ActiveTab returns the currently selected tab index (0=Connections, 1=Gateway, 2=Vault).
func (p *Panel) ActiveTab() int {
	return p.activeTab
}

func (p *Panel) askConfirm(title, msg, actionLabel string, fn func()) {
	p.confirmTitle = title
	p.confirmMsg = msg
	p.confirmAction = actionLabel
	p.confirmFn = fn
	p.confirmOpen = true
}

// View renders the entire mcptray panel in immediate-mode mygo/ui using only the
// defined spacing scale, type scale, and 5 color tokens.
func (p *Panel) View(c *mui.Context) {
	if !p.confirmOpen && p.actions.Hide != nil && (c.Shortcut(0, mui.KeyEscape) || c.Shortcut(mui.Cmd, mui.KeyW)) {
		p.actions.Hide()
	}
	if p.actions.Quit != nil {
		c.OnShortcut(mui.Cmd, mui.KeyQ, p.actions.Quit)
	}

	now := p.now()
	health := p.snap.Health(now)
	pal := paletteFor(c)

	// Centered max-width container prevents horizontal sprawl at 1440px while filling 390px cleanly.
	mui.Column(c).Fill().Background(pal.canvas).AlignItems(mui.Center).Children(func() {
		mui.Column(c).Fill().MaxWidth(contentMaxWidth).Padding(space4).Gap(space3).Children(func() {
			// Header
			mui.Row(c).Gap(space2).AlignItems(mui.Center).Children(func() {
				mui.Text(c, "mcptray").FontSize(typeTitle).Bold().TextColor(pal.ink)
				statusPill(c, healthLabel(health), healthTone(health))
				mui.Spacer(c)
				if mui.Button(c.Key("hdr-refresh"), "Refresh").Label("Refresh all").Clicked() && p.actions.RefreshAll != nil {
					p.actions.RefreshAll(p.activeTab == 2 || p.snap.VaultLoaded)
				}
				if mui.Button(c.Key("hdr-doctor"), "Doctor").Label("Run doctor checks").Clicked() && p.actions.Doctor != nil {
					p.actions.Doctor()
				}
			})

			// Primary navigation
			prevTab := p.activeTab
			mui.Tabs(c.Key("main-tabs"), &p.activeTab, "Connections", "Gateway", "Vault")
			if p.activeTab == 2 && (!p.vaultSeen || prevTab != 2 && !p.snap.VaultLoaded) {
				p.vaultSeen = true
				if p.actions.RefreshVault != nil {
					p.actions.RefreshVault()
				}
			}

			mui.Divider(c)

			// Scrollable screen body
			mui.Scroll(c.Key("tab-scroll")).Grow(1).Children(func() {
				if len(p.snap.DoctorIssues) > 0 {
					mui.Column(c).Gap(space1).Padding(space2).Children(func() {
						for _, issue := range p.snap.DoctorIssues {
							mui.Text(c, issue).FontSize(typeMeta).TextColor(pal.ink)
						}
					})
				}
				switch p.activeTab {
				case 0:
					p.renderConnectionsTab(c, now)
				case 1:
					p.renderGatewayTab(c)
				case 2:
					p.renderVaultTab(c)
				}
			})

			mui.Divider(c)

			// Persistent footer: primary Export CTA on Connections tab + Quit
			mui.Row(c).Gap(space2).AlignItems(mui.Center).Children(func() {
				if p.snap.LastAction != "" {
					mui.Text(c, p.snap.LastAction).Grow(1).FontSize(typeMeta).TextColor(pal.muted)
				} else {
					mui.Spacer(c)
				}
				if p.activeTab == 0 && p.actions.ExportMCPGW != nil {
					if mui.PrimaryButton(c.Key("export-mcpgw"), "Export -> mcpgw").
						Label("Export connections to mcpgw").Clicked() {
						p.actions.ExportMCPGW()
					}
				}
				if p.actions.Quit != nil {
					if mui.Button(c.Key("ftr-quit"), "Quit").Label("Quit mcptray").Clicked() {
						p.actions.Quit()
					}
				}
			})
		})
	})

	if p.confirmOpen {
		choice := mui.AlertDialogWith(
			c,
			&p.confirmOpen,
			p.confirmTitle,
			p.confirmMsg,
			mui.AlertButton{Label: "Cancel"},
			mui.AlertButton{Label: p.confirmAction, Destructive: true},
		)
		if choice == 1 && p.confirmFn != nil {
			fn := p.confirmFn
			p.confirmFn = nil
			fn()
		}
	}
}

func healthLabel(h state.HealthLevel) string {
	switch h {
	case state.HealthOK:
		return "OK"
	case state.HealthAttention:
		return "Attention"
	default:
		return "Error"
	}
}

func healthTone(h state.HealthLevel) pillTone {
	switch h {
	case state.HealthOK:
		return pillAccent
	case state.HealthAttention:
		return pillNeutral
	default:
		return pillAlert
	}
}
