package ui

import (
	"fmt"
	"strings"

	mui "github.com/egoist/mygo/ui"
)

func secretStatusTone(status string) pillTone {
	switch status {
	case "active":
		return pillAccent
	case "expired", "revoked":
		return pillAlert
	default:
		return pillNeutral
	}
}

func (p *Panel) renderVaultTab(c *mui.Context) {
	pal := paletteFor(c)
	mui.Column(c).Padding(space1).Gap(space3).Children(func() {
		if p.snap.OpqErr != "" {
			mui.Text(c, p.snap.OpqErr).FontSize(typeBody).Bold().TextColor(pal.ink)
		}

		active, expired, revoked := 0, 0, 0
		for _, s := range p.snap.Secrets {
			switch s.Status {
			case "active":
				active++
			case "expired":
				expired++
			case "revoked":
				revoked++
			}
		}

		mui.Row(c).Gap(space2).AlignItems(mui.Center).Children(func() {
			statusPill(c, fmt.Sprintf("%d active", active), pillAccent)
			if expired > 0 {
				statusPill(c, fmt.Sprintf("%d expired", expired), pillAlert)
			}
			if revoked > 0 {
				statusPill(c, fmt.Sprintf("%d revoked", revoked), pillAlert)
			}
			mui.Spacer(c)
			if mui.Button(c.Key("vault-prune"), "Prune").
				Label("Prune expired secrets").
				Disabled(expired == 0).Clicked() && p.actions.PruneSecrets != nil {
				p.askConfirm(
					"Prune expired?",
					fmt.Sprintf("Deletes %d expired secret(s).", expired),
					"Prune",
					p.actions.PruneSecrets,
				)
			}
		})

		mui.Column(c).Gap(space2).Children(func() {
			for _, sec := range p.snap.Secrets {
				sec := sec
				mui.Row(c.Key("sec-"+sec.Name)).
					MinHeight(rowMinHeight).
					Padding(space2, space3).
					Gap(space2).
					AlignItems(mui.Center).
					Background(pal.surface).
					Radius(radiusMD).
					Children(func() {
						mui.Text(c, sec.Name).Grow(1).FontSize(typeBody).TextColor(pal.ink)
						statusPill(c, sec.Status, secretStatusTone(sec.Status))
						if sec.Status == "active" {
							if mui.Button(c.Key("revoke-"+sec.Name), "Revoke").
								Label("Revoke secret "+sec.Name).Clicked() && p.actions.RevokeSecret != nil {
								name := sec.Name
								p.askConfirm(
									fmt.Sprintf("Revoke %s?", name),
									"Wipes the secret in opq.",
									"Revoke",
									func() { p.actions.RevokeSecret(name) },
								)
							}
						}
					})
			}
		})

		mui.Column(c).Padding(space3).Gap(space2).Background(pal.surface).Radius(radiusMD).Children(func() {
			mui.Text(c, "Audit").FontSize(typeHeading).Bold().TextColor(pal.ink)
			lines := make([]string, 0, len(p.snap.Audit))
			for _, entry := range p.snap.Audit {
				target := entry.SecretName
				if target == "" && len(entry.SecretNames) > 0 {
					target = entry.SecretNames[0]
				}
				lines = append(lines, fmt.Sprintf("%s  %s  %s", entry.Timestamp, entry.Action, target))
			}
			auditText := strings.Join(lines, "\n")
			mui.TextArea(c.Key("vault-audit-tail"), &auditText).
				ReadOnly(true).
				Label("Vault audit log").
				FontSize(typeMeta).
				Height(150)
		})
	})
}
