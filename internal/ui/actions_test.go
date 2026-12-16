package ui

import (
	"github.com/coreaiutils/mcptray/internal/adapters"
	"github.com/coreaiutils/mcptray/internal/state"
	mui "github.com/egoist/mygo/ui"
	"testing"
)

func TestStaticConnectionActions(t *testing.T) {
	for _, auth := range []string{"api_key", "bearer", "basic"} {
		p := NewPanel(Actions{})
		p.SetSnapshot(state.Snapshot{Connections: []adapters.ConnectionStatus{{Name: "example", AuthType: auth, TokenStatus: "active"}}, DoctorIssues: []string{"check failed"}})
		tt := mui.NewTester(p.View, 440, 560)
		for _, label := range []string{"Login example", "Refresh token for example", "Logout example"} {
			if _, ok := tt.Find(label); ok {
				t.Fatal(auth, label)
			}
		}
		for _, label := range []string{"Refresh all", "Schema", "check failed", auth + " · Managed via CLI"} {
			if !tt.HasText(label) {
				t.Fatal(auth, label)
			}
		}
	}
}
