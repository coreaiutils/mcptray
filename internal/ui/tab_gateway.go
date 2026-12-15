package ui

import (
	"fmt"
	"strings"

	mui "github.com/egoist/mygo/ui"
)

func metricCell(c *mui.Context, key, value, label string) {
	pal := paletteFor(c)
	mui.Column(c.Key(key)).Grow(1).Gap(space1).Children(func() {
		mui.Text(c, value).FontSize(typeHeading).Bold().TextColor(pal.ink)
		mui.Text(c, label).FontSize(typeMeta).TextColor(pal.muted)
	})
}

func (p *Panel) renderGatewayTab(c *mui.Context) {
	pal := paletteFor(c)
	mui.Column(c).Padding(space1).Gap(space3).Children(func() {
		if p.snap.McpgwErr != "" {
			mui.Text(c, p.snap.McpgwErr).FontSize(typeBody).Bold().TextColor(pal.ink)
		}

		mui.Column(c).Padding(space3).Gap(space3).Background(pal.surface).Radius(radiusMD).Children(func() {
			statusText, tone := "Stopped", pillAlert
			if p.snap.Daemon.Running {
				statusText, tone = "Running", pillAccent
			}
			mui.Row(c).Gap(space2).AlignItems(mui.Center).Children(func() {
				mui.Text(c, "Daemon").FontSize(typeHeading).Bold().TextColor(pal.ink)
				statusPill(c, statusText, tone)
				if p.snap.Daemon.ReadOnlyRunning {
					statusPill(c, "RO", pillNeutral)
				}
				mui.Spacer(c)
				if p.snap.GatewayDoctor != nil && !p.snap.GatewayDoctor.ManifestValid {
					statusPill(c, "Invalid", pillAlert)
				}
			})

			if p.snap.GatewayDoctor != nil || p.snap.GatewayStats != nil {
				mui.Row(c).Gap(space3).Children(func() {
					if p.snap.GatewayDoctor != nil {
						metricCell(c, "m-srv", fmt.Sprintf("%d", p.snap.GatewayDoctor.Servers), "Servers")
					}
					if st := p.snap.GatewayStats; st != nil {
						metricCell(c, "m-calls", fmt.Sprintf("%d", st.TotalCalls), "Calls")
						metricCell(c, "m-saved", fmt.Sprintf("%.0f%%", st.TokensSavedPct), "Saved")
						metricCell(c, "m-p50", fmt.Sprintf("%.0fms", st.P50WallMS), "P50")
						metricCell(c, "m-p95", fmt.Sprintf("%.0fms", st.P95WallMS), "P95")
					}
				})
			}
		})

		mui.Column(c).Padding(space3).Gap(space2).Background(pal.surface).Radius(radiusMD).Children(func() {
			mui.Text(c, "daemon.log").FontSize(typeHeading).Bold().TextColor(pal.ink)
			logText := strings.Join(p.snap.DaemonLog, "\n")
			mui.TextArea(c.Key("gateway-daemon-log"), &logText).
				ReadOnly(true).
				Label("Gateway daemon log").
				FontSize(typeMeta).
				Height(220)
		})
	})
}
