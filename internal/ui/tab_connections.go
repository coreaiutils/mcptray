package ui

import (
	"fmt"
	"strings"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/coreaiutils/mcptray/internal/state"
)

func connNeedsAuth(eff string) bool {
	switch eff {
	case "expired", "revoked", "missing", "unauthenticated", "reauth_required", "expiring":
		return true
	default:
		return false
	}
}

func connStatusTone(eff string) pillTone {
	switch eff {
	case "active":
		return pillAccent
	case "expired", "revoked", "reauth_required":
		return pillAlert
	default:
		return pillNeutral
	}
}

func (p *Panel) renderConnectionsTab(c *mui.Context, now time.Time) {
	pal := paletteFor(c)
	// space1 padding keeps 2px+1px focus rings unclipped inside Scroll.
	mui.Column(c).Padding(space1).Gap(space3).Children(func() {
		if p.snap.OactlErr != "" {
			mui.Text(c, p.snap.OactlErr).FontSize(typeBody).Bold().TextColor(pal.ink)
		}

		if len(p.snap.Connections) == 0 {
			mui.Text(c, "No connections").FontSize(typeBody).TextColor(pal.muted)
			return
		}

		for _, conn := range p.snap.Connections {
			conn := conn
			eff := state.EffectiveTokenState(conn, now)
			loggingIn := p.snap.ActiveLogins[conn.Name]
			needsAuth := connNeedsAuth(eff)

			mui.Column(c.Key("conn-" + conn.Name)).
				Padding(space3).
				Gap(space2).
				Background(pal.surface).
				Radius(radiusMD).
				Children(func() {
					mui.Row(c).Gap(space2).AlignItems(mui.Center).Children(func() {
						mui.Text(c, conn.Name).FontSize(typeHeading).Bold().TextColor(pal.ink)
						statusPill(c, conn.Kind, pillNeutral)
						statusPill(c, eff, connStatusTone(eff))
						mui.Spacer(c)
						if conn.ExpiresAt != nil && (eff == "active" || eff == "expiring") {
							rem := conn.ExpiresAt.Sub(now).Round(time.Minute)
							mui.Text(c, rem.String()).FontSize(typeMeta).TextColor(pal.muted)
						}
						if conn.ToolCount > 0 {
							mui.Textf(c, "%d", conn.ToolCount).FontSize(typeMeta).Bold().TextColor(pal.ink)
						}
					})

					mui.Text(c, conn.URL).FontSize(typeMeta).TextColor(pal.muted)

					if len(conn.Scopes) > 0 {
						mui.Text(c, strings.Join(conn.Scopes, " · ")).FontSize(typeMeta).TextColor(pal.muted)
					}

					mui.Row(c).Gap(space2).Children(func() {
						if loggingIn {
							if mui.Button(c.Key("auth-primary-"+conn.Name), "Cancel Login").
								Label("Cancel login for "+conn.Name).Clicked() && p.actions.CancelLogin != nil {
								p.actions.CancelLogin(conn.Name)
							}
						} else if conn.AuthType == "oauth2" {
							// Only highlight Login as primary CTA when auth actually needs attention.
							var loginBtn mui.Element
							if needsAuth {
								loginBtn = mui.PrimaryButton(c.Key("auth-primary-"+conn.Name), "Login")
							} else {
								loginBtn = mui.Button(c.Key("auth-primary-"+conn.Name), "Login")
							}
							if loginBtn.Label("Login "+conn.Name).Clicked() && p.actions.Login != nil {
								p.actions.Login(conn.Name)
							}
							if mui.Button(c.Key("refresh-"+conn.Name), "Refresh").
								Label("Refresh token for "+conn.Name).Clicked() && p.actions.RefreshConn != nil {
								p.actions.RefreshConn(conn.Name)
							}
							if mui.Button(c.Key("logout-"+conn.Name), "Logout").
								Label("Logout "+conn.Name).Clicked() && p.actions.Logout != nil {
								name := conn.Name
								p.askConfirm(
									fmt.Sprintf("Logout %s?", name),
									"Revokes tokens in opq.",
									"Logout",
									func() { p.actions.Logout(name) },
								)
							}
						}
						if conn.AuthType != "" && conn.AuthType != "none" && conn.AuthType != "oauth2" {
							mui.Text(c, conn.AuthType+" · Managed via CLI").FontSize(typeMeta).TextColor(pal.muted)
						}
						if mui.Button(c.Key("schema-"+conn.Name), "Schema").
							Label("Refresh schema for "+conn.Name).Clicked() && p.actions.SchemaRefresh != nil {
							p.actions.SchemaRefresh(conn.Name)
						}
					})
				})
		}
	})
}
