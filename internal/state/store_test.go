package state

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coreaiutils/mcptray/internal/adapters"
)

type stubOactl struct {
	mu      sync.Mutex
	items   []adapters.ConnectionStatus
	calls   atomic.Int32
	delay   time.Duration
	loginCh chan struct{}
}

func (s *stubOactl) Status(_ context.Context) ([]adapters.ConnectionStatus, error) {
	s.calls.Add(1)
	if s.delay > 0 {
		time.Sleep(s.delay)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]adapters.ConnectionStatus(nil), s.items...), nil
}
func (s *stubOactl) Doctor(context.Context) (*adapters.DoctorReport, error) {
	return &adapters.DoctorReport{OK: true}, nil
}
func (s *stubOactl) Login(ctx context.Context, _ string) error {
	if s.loginCh != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-s.loginCh:
		}
	}
	return nil
}
func (s *stubOactl) Refresh(context.Context, string) error       { return nil }
func (s *stubOactl) Logout(context.Context, string) error        { return nil }
func (s *stubOactl) SchemaRefresh(context.Context, string) error { return nil }
func (s *stubOactl) ExportMCPGW(context.Context) error           { return nil }

type stubMcpgw struct {
	running bool
}

func (s *stubMcpgw) DaemonStatus() adapters.DaemonState {
	return adapters.DaemonState{Running: s.running}
}
func (s *stubMcpgw) Stats(context.Context) (*adapters.GatewayStats, error) {
	return &adapters.GatewayStats{TotalCalls: 10, TokensSavedPct: 92.5}, nil
}
func (s *stubMcpgw) Doctor(context.Context) (*adapters.GatewayDoctor, error) {
	return &adapters.GatewayDoctor{Healthy: true, ManifestValid: true, Servers: 4}, nil
}
func (s *stubMcpgw) TailLog(int) ([]string, error) { return []string{"ok"}, nil }

type stubOpq struct {
	listCalls atomic.Int32
}

func (s *stubOpq) List(context.Context) ([]adapters.SecretEntry, error) {
	s.listCalls.Add(1)
	return []adapters.SecretEntry{{Name: "k1", Status: "active"}}, nil
}
func (s *stubOpq) Audit(context.Context, int) ([]adapters.AuditEntry, error) {
	return []adapters.AuditEntry{{Action: "set", SecretName: "k1"}}, nil
}
func (s *stubOpq) Revoke(context.Context, string) error  { return nil }
func (s *stubOpq) Prune(context.Context) (string, error) { return "pruned 0", nil }

func TestNotifierDeduplicationAndTransitions(t *testing.T) {
	base := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	expSoon := base.Add(5 * time.Minute)
	expLater := base.Add(45 * time.Minute)

	var alerts []Alert
	n := NewNotifier(func(a Alert) { alerts = append(alerts, a) })

	conns := []adapters.ConnectionStatus{
		{Name: "cloudflare", AuthType: "oauth2", TokenStatus: "active", ExpiresAt: &expSoon, Generation: 1},
	}

	// First pass emits expiring once.
	n.Evaluate(conns, base)
	n.Evaluate(conns, base.Add(1*time.Minute))
	if len(alerts) != 1 || alerts[0].Kind != AlertExpiring {
		t.Fatalf("expected 1 expiring alert, got %+v", alerts)
	}

	// Transition to expired emits reauth_required once.
	n.Evaluate(conns, base.Add(6*time.Minute))
	n.Evaluate(conns, base.Add(7*time.Minute))
	if len(alerts) != 2 || alerts[1].Kind != AlertReauthRequired {
		t.Fatalf("expected 2nd alert reauth_required, got %+v", alerts)
	}

	// After refresh (gen 2, active), no new alert; if gen 2 later expires, alerts again.
	conns[0].Generation = 2
	conns[0].ExpiresAt = &expLater
	n.Evaluate(conns, base.Add(8*time.Minute))
	if len(alerts) != 2 {
		t.Fatalf("expected no alert when active, got %+v", alerts)
	}
	n.Evaluate(conns, base.Add(40*time.Minute))
	if len(alerts) != 3 || alerts[2].Generation != 2 || alerts[2].Kind != AlertExpiring {
		t.Fatalf("expected gen 2 expiring alert, got %+v", alerts)
	}
}

func TestTickNeverInvokesOpqAndSingleflightCoalesces(t *testing.T) {
	oactl := &stubOactl{
		delay: 40 * time.Millisecond,
		items: []adapters.ConnectionStatus{{Name: "linear", AuthType: "oauth2", TokenStatus: "active"}},
	}
	mcpgw := &stubMcpgw{running: true}
	opq := &stubOpq{}

	store := NewStore(oactl, mcpgw, opq, NewNotifier(nil), nil)

	// Concurrent RefreshOactl calls must coalesce via singleflight.
	var wg sync.WaitGroup
	for range 5 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = store.RefreshOactl(context.Background())
		}()
	}
	wg.Wait()
	if got := oactl.calls.Load(); got != 1 {
		t.Fatalf("singleflight expected 1 Status call, got %d", got)
	}

	// Tick must NEVER invoke opq.List or oactl.Status.
	store.Tick()
	store.Tick()
	if got := opq.listCalls.Load(); got != 0 {
		t.Fatalf("Tick must not invoke opq.List, got %d calls", got)
	}
	if got := oactl.calls.Load(); got != 1 {
		t.Fatalf("Tick must not invoke oactl.Status, got %d calls", got)
	}

	// On-demand RefreshVault invokes opq.List once.
	if err := store.RefreshVault(context.Background()); err != nil {
		t.Fatalf("RefreshVault: %v", err)
	}
	if got := opq.listCalls.Load(); got != 1 {
		t.Fatalf("expected 1 opq.List call on demand, got %d", got)
	}
}
