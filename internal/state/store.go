package state

import (
	"context"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"golang.org/x/sync/singleflight"

	"github.com/coreaiutils/mcptray/internal/adapters"
)

// OactlProvider is the narrow consumer interface for oactl operations.
type OactlProvider interface {
	Status(ctx context.Context) ([]adapters.ConnectionStatus, error)
	Doctor(ctx context.Context) (*adapters.DoctorReport, error)
	Login(ctx context.Context, name string) error
	Refresh(ctx context.Context, name string) error
	Logout(ctx context.Context, name string) error
	SchemaRefresh(ctx context.Context, name string) error
	ExportMCPGW(ctx context.Context) error
}

// McpgwProvider is the narrow consumer interface for mcpgw operations.
type McpgwProvider interface {
	DaemonStatus() adapters.DaemonState
	Stats(ctx context.Context) (*adapters.GatewayStats, error)
	Doctor(ctx context.Context) (*adapters.GatewayDoctor, error)
	TailLog(maxLines int) ([]string, error)
}

// OpqProvider is the narrow consumer interface for opq operations (never Get).
type OpqProvider interface {
	List(ctx context.Context) ([]adapters.SecretEntry, error)
	Audit(ctx context.Context, tail int) ([]adapters.AuditEntry, error)
	Revoke(ctx context.Context, name string) error
	Prune(ctx context.Context) (string, error)
}

// HealthLevel summarizes overall tray health for the header and icon badge.
type HealthLevel string

const (
	HealthOK        HealthLevel = "ok"
	HealthAttention HealthLevel = "attention"
	HealthError     HealthLevel = "error"
)

// Snapshot is an immutable point-in-time view rendered by the UI.
type Snapshot struct {
	Connections   []adapters.ConnectionStatus
	OactlErr      string
	OactlDoctor   *adapters.DoctorReport
	ActiveLogins  map[string]bool
	Daemon        adapters.DaemonState
	GatewayStats  *adapters.GatewayStats
	GatewayDoctor *adapters.GatewayDoctor
	DaemonLog     []string
	McpgwErr      string
	VaultLoaded   bool
	Secrets       []adapters.SecretEntry
	Audit         []adapters.AuditEntry
	OpqErr        string
	DoctorIssues  []string
	DoctorFailed  bool
	LastAction    string
	UpdatedAt     time.Time
}

// Health computes the aggregate tray health purely from the cached snapshot.
func (s Snapshot) Health(now time.Time) HealthLevel {
	if s.DoctorFailed || s.OactlErr != "" || s.McpgwErr != "" {
		return HealthError
	}
	attention := len(s.DoctorIssues) > 0 || !s.Daemon.Running
	for _, c := range s.Connections {
		switch EffectiveTokenState(c, now) {
		case "expired", "revoked", "reauth_required":
			return HealthError
		case "expiring", "missing":
			attention = true
		}
	}
	if attention {
		return HealthAttention
	}
	return HealthOK
}

// Store coordinates singleflight refreshes, watchers, login cancellation, and notifications.
type Store struct {
	oactl    OactlProvider
	mcpgw    McpgwProvider
	opq      OpqProvider
	notifier *Notifier
	now      func() time.Time
	onChange func(Snapshot)

	sf singleflight.Group

	mu           sync.RWMutex
	snap         Snapshot
	loginCancels map[string]context.CancelFunc
}

// NewStore creates a Store backed by the three CLI providers.
func NewStore(
	oactl OactlProvider,
	mcpgw McpgwProvider,
	opq OpqProvider,
	notifier *Notifier,
	onChange func(Snapshot),
) *Store {
	return &Store{
		oactl:        oactl,
		mcpgw:        mcpgw,
		opq:          opq,
		notifier:     notifier,
		now:          time.Now,
		onChange:     onChange,
		snap:         Snapshot{ActiveLogins: map[string]bool{}},
		loginCancels: make(map[string]context.CancelFunc),
	}
}

// Snapshot returns a copy of the latest state snapshot safe for UI rendering.
func (s *Store) Snapshot() Snapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.snap
	cp.DoctorIssues = slices.Clone(s.snap.DoctorIssues)
	cp.Connections = slices.Clone(s.snap.Connections)
	cp.DaemonLog = slices.Clone(s.snap.DaemonLog)
	cp.Secrets = slices.Clone(s.snap.Secrets)
	cp.Audit = slices.Clone(s.snap.Audit)
	cp.ActiveLogins = maps.Clone(s.snap.ActiveLogins)
	return cp
}

func (s *Store) notifyChange() {
	if s.onChange != nil {
		s.onChange(s.Snapshot())
	}
}

// RefreshOactl fetches `oactl status --json` via singleflight and evaluates alerts.
func (s *Store) RefreshOactl(ctx context.Context) error {
	if s.oactl == nil {
		return nil
	}
	_, err, _ := s.sf.Do("oactl", func() (any, error) {
		items, err := s.oactl.Status(ctx)
		now := s.now()
		s.mu.Lock()
		if err != nil {
			s.snap.OactlErr = err.Error()
		} else {
			s.snap.OactlErr = ""
			s.snap.Connections = items
		}
		s.snap.UpdatedAt = now
		s.mu.Unlock()

		if err == nil && s.notifier != nil {
			s.notifier.Evaluate(items, now)
		}
		s.notifyChange()
		return nil, err
	})
	return err
}

// RefreshGateway probes mcpgw's UDS sockets, fetches stats, and tails daemon.log.
func (s *Store) RefreshGateway(ctx context.Context) error {
	if s.mcpgw == nil {
		return nil
	}
	_, err, _ := s.sf.Do("mcpgw", func() (any, error) {
		daemon := s.mcpgw.DaemonStatus()
		stats, statsErr := s.mcpgw.Stats(ctx)
		logLines, _ := s.mcpgw.TailLog(200)

		s.mu.Lock()
		s.snap.Daemon = daemon
		s.snap.DaemonLog = logLines
		if statsErr != nil {
			s.snap.McpgwErr = statsErr.Error()
		} else {
			s.snap.McpgwErr = ""
			s.snap.GatewayStats = stats
		}
		s.snap.UpdatedAt = s.now()
		s.mu.Unlock()

		s.notifyChange()
		return nil, statsErr
	})
	return err
}

// RefreshVault loads `opq list --json` and `opq audit --json --tail 50` ON DEMAND ONLY.
func (s *Store) RefreshVault(ctx context.Context) error {
	if s.opq == nil {
		return nil
	}
	_, err, _ := s.sf.Do("opq", func() (any, error) {
		secrets, listErr := s.opq.List(ctx)
		audit, auditErr := s.opq.Audit(ctx, 50)

		var combinedErr string
		if listErr != nil {
			combinedErr = listErr.Error()
		} else if auditErr != nil {
			combinedErr = auditErr.Error()
		}

		s.mu.Lock()
		s.snap.VaultLoaded = true
		if listErr == nil {
			s.snap.Secrets = secrets
		}
		if auditErr == nil {
			s.snap.Audit = audit
		}
		s.snap.OpqErr = combinedErr
		s.snap.UpdatedAt = s.now()
		s.mu.Unlock()

		s.notifyChange()
		if listErr != nil {
			return nil, listErr
		}
		return nil, auditErr
	})
	return err
}

// RefreshAll refreshes oactl and mcpgw in parallel; opq is refreshed only if includeVault is true.
func (s *Store) RefreshAll(ctx context.Context, includeVault bool) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		_ = s.RefreshOactl(ctx)
	}()
	go func() {
		defer wg.Done()
		_ = s.RefreshGateway(ctx)
	}()
	if includeVault {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.RefreshVault(ctx)
		}()
	}
	wg.Wait()
}

// RunDoctor runs both `oactl doctor --json` and `mcpgw doctor --json`.
func (s *Store) RunDoctor(ctx context.Context) {
	s.SetLastAction("Checking...")
	var oDoc *adapters.DoctorReport
	var mDoc *adapters.GatewayDoctor
	var oErr, mErr error
	var wg sync.WaitGroup
	if s.oactl != nil {
		wg.Go(func() { oDoc, oErr = s.oactl.Doctor(ctx) })
	}
	if s.mcpgw != nil {
		wg.Go(func() { mDoc, mErr = s.mcpgw.Doctor(ctx) })
	}
	wg.Wait()

	var issues []string
	failed := false
	if oDoc != nil {
		failed = !oDoc.OK
		for _, check := range oDoc.Checks {
			if check.Status == "ok" {
				continue
			}
			failed = failed || check.Status != "warn"
			issues = append(issues, fmt.Sprintf("oactl [%s] %s · %s", check.Status, check.Name, check.Message))
		}
	}
	if oErr != nil || oDoc == nil || (!oDoc.OK && len(issues) == 0) {
		failed = true
		issues = append(issues, "oactl check failed. Run oactl doctor for details.")
	}
	switch {
	case mErr != nil || mDoc == nil:
		issues = append(issues, "mcpgw check failed. Run mcpgw doctor for details.")
		failed = true
	case !mDoc.ManifestValid:
		issues = append(issues, "mcpgw reported an invalid manifest.")
		failed = true
	case !mDoc.Healthy:
		issues = append(issues, "mcpgw reported an unhealthy gateway.")
		failed = true
	}
	s.mu.Lock()
	s.snap.OactlDoctor = oDoc
	s.snap.GatewayDoctor = mDoc
	s.snap.DoctorIssues = issues
	s.snap.DoctorFailed = failed
	switch {
	case failed:
		s.snap.LastAction = "Doctor failed"
	case len(issues) > 0:
		s.snap.LastAction = "Doctor warnings"
	default:
		s.snap.LastAction = "Doctor passed"
	}
	s.snap.UpdatedAt = s.now()
	s.mu.Unlock()
	s.notifyChange()
}

// Tick recalculates in-memory TTL expiry states and evaluates notifications
// WITHOUT spawning any subprocesses (keeping opq's audit log clean).
func (s *Store) Tick() {
	now := s.now()
	s.mu.RLock()
	conns := slices.Clone(s.snap.Connections)
	s.mu.RUnlock()

	if s.notifier != nil && len(conns) > 0 {
		s.notifier.Evaluate(conns, now)
	}
	s.notifyChange()
}

// StartLogin launches at most one concurrent `oactl login <conn>` per connection.
func (s *Store) StartLogin(parent context.Context, conn string) bool {
	if s.oactl == nil || conn == "" {
		return false
	}
	s.mu.Lock()
	if _, active := s.loginCancels[conn]; active {
		s.mu.Unlock()
		return false
	}
	ctx, cancel := context.WithCancel(parent)
	s.loginCancels[conn] = cancel
	s.snap.ActiveLogins[conn] = true
	s.snap.LastAction = fmt.Sprintf("Logging in to %s...", conn)
	s.mu.Unlock()
	s.notifyChange()

	go func() {
		defer cancel()
		err := s.oactl.Login(ctx, conn)

		s.mu.Lock()
		delete(s.loginCancels, conn)
		delete(s.snap.ActiveLogins, conn)
		if err != nil {
			s.snap.LastAction = fmt.Sprintf("Login %s failed: %v", conn, err)
		} else {
			s.snap.LastAction = fmt.Sprintf("Logged in to %s.", conn)
		}
		s.mu.Unlock()

		_ = s.RefreshOactl(parent)
	}()
	return true
}

// CancelLogin cancels an in-flight interactive login for conn.
func (s *Store) CancelLogin(conn string) {
	s.mu.Lock()
	cancel := s.loginCancels[conn]
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// SetLastAction updates the footer status message.
func (s *Store) SetLastAction(msg string) {
	s.mu.Lock()
	s.snap.LastAction = msg
	s.mu.Unlock()
	s.notifyChange()
}

// StartWatchers registers mygo.WatchFiles on oactl config/meta and mcpgw state
// (explicitly ignoring daemon.log, sockets, locks, blobs, and NEVER watching opq).
func (s *Store) StartWatchers(ctx context.Context, homeDir string) func() {
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if homeDir == "" {
		return func() {}
	}

	cfgDir := os.Getenv("XDG_CONFIG_HOME")
	if cfgDir == "" {
		cfgDir = filepath.Join(homeDir, ".config")
	}
	stateDir := os.Getenv("XDG_STATE_HOME")
	if stateDir == "" {
		stateDir = filepath.Join(homeDir, ".local", "state")
	}

	watchTargets := []struct {
		dir    string
		ignore func(path string, isDir bool) bool
		onFire func()
	}{
		{
			dir: filepath.Join(cfgDir, "oactl"),
			onFire: func() {
				_ = s.RefreshOactl(ctx)
			},
		},
		{
			dir: filepath.Join(stateDir, "oactl", "meta"),
			onFire: func() {
				_ = s.RefreshOactl(ctx)
			},
		},
		{
			dir: filepath.Join(homeDir, ".mcp_gateway"),
			ignore: func(path string, isDir bool) bool {
				base := filepath.Base(path)
				if isDir && (base == "blobs" || base == "vfs") {
					return true
				}
				return base == "daemon.log" ||
					strings.HasSuffix(base, ".sock") ||
					strings.HasSuffix(base, ".lock") ||
					strings.HasSuffix(base, ".tmp")
			},
			onFire: func() {
				_ = s.RefreshGateway(ctx)
			},
		},
	}

	var watchers []*mygo.FileWatcher
	for _, target := range watchTargets {
		if info, err := os.Stat(target.dir); err != nil || !info.IsDir() {
			continue
		}
		w, err := mygo.WatchFiles(ctx, target.dir, mygo.FileWatchOptions{
			Debounce: 500 * time.Millisecond,
			MaxDelay: 2 * time.Second,
			Ignore:   target.ignore,
		})
		if err != nil {
			continue
		}
		watchers = append(watchers, w)
		onFire := target.onFire
		go func() {
			for {
				events, err := w.Next(ctx)
				if err != nil {
					return
				}
				if len(events) > 0 {
					onFire()
				}
			}
		}()
	}

	return func() {
		for _, w := range watchers {
			_ = w.Close()
		}
	}
}
