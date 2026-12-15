package state

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/coreaiutils/mcptray/internal/adapters"
)

// ExpiringThreshold is the remaining TTL window that triggers an "expiring" alert.
const ExpiringThreshold = 10 * time.Minute

// AlertKind classifies an oactl connection notification.
type AlertKind string

const (
	AlertExpiring       AlertKind = "expiring"
	AlertReauthRequired AlertKind = "reauth_required"
)

// Alert describes a deduplicated notification emitted from the oactl snapshot.
type Alert struct {
	ConnName   string
	Kind       AlertKind
	Generation int64
	Title      string
	Body       string
}

type alertKey struct {
	conn string
	gen  int64
	kind AlertKind
}

// Notifier deduplicates OS notifications strictly from oactl connection state
// so opq secrets never trigger duplicate alerts.
type Notifier struct {
	mu   sync.Mutex
	seen map[alertKey]struct{}
	emit func(Alert)
}

// NewNotifier creates a Notifier invoking emit for each new alert transition.
func NewNotifier(emit func(Alert)) *Notifier {
	return &Notifier{
		seen: make(map[alertKey]struct{}),
		emit: emit,
	}
}

// EffectiveTokenState computes the current display/alert state for a connection
// purely in memory using now and cached expires_at / invalid_grant_until metadata.
func EffectiveTokenState(c adapters.ConnectionStatus, now time.Time) string {
	if c.AuthType == "" || c.AuthType == "none" {
		return "none"
	}
	if c.InvalidAt != nil && now.Before(*c.InvalidAt) {
		return "reauth_required"
	}
	st := strings.ToLower(strings.TrimSpace(c.TokenStatus))
	switch st {
	case "revoked", "expired", "missing", "unauthenticated", "reauth_required":
		return st
	case "active", "valid":
		if c.ExpiresAt != nil {
			rem := c.ExpiresAt.Sub(now)
			if rem <= 0 {
				return "expired"
			}
			if rem <= ExpiringThreshold {
				return "expiring"
			}
		}
		return "active"
	default:
		if st == "" {
			return "missing"
		}
		return st
	}
}

// Evaluate inspects connections against now and emits alerts only on new
// (conn, generation, kind) transitions. Returns the alerts emitted in this pass.
func (n *Notifier) Evaluate(conns []adapters.ConnectionStatus, now time.Time) []Alert {
	n.mu.Lock()
	defer n.mu.Unlock()

	var emitted []Alert
	for _, c := range conns {
		eff := EffectiveTokenState(c, now)
		var kind AlertKind
		var title, body string

		switch eff {
		case "expiring":
			kind = AlertExpiring
			rem := time.Duration(0)
			if c.ExpiresAt != nil {
				rem = c.ExpiresAt.Sub(now).Round(time.Minute)
			}
			title = fmt.Sprintf("oactl: %s token expiring", c.Name)
			body = fmt.Sprintf("Access token expires in ~%s. Click to refresh or re-login.", rem)
		case "expired", "revoked", "reauth_required":
			kind = AlertReauthRequired
			title = fmt.Sprintf("oactl: %s needs login", c.Name)
			body = fmt.Sprintf("Connection %q is %s. Click to run oactl login.", c.Name, eff)
		case "active":
			// Clear prior alerts for older generations once healthy again.
			for k := range n.seen {
				if k.conn == c.Name && k.gen <= c.Generation {
					delete(n.seen, k)
				}
			}
			continue
		default:
			continue
		}

		key := alertKey{conn: c.Name, gen: c.Generation, kind: kind}
		if _, already := n.seen[key]; already {
			continue
		}
		n.seen[key] = struct{}{}
		alert := Alert{
			ConnName:   c.Name,
			Kind:       kind,
			Generation: c.Generation,
			Title:      title,
			Body:       body,
		}
		emitted = append(emitted, alert)
		if n.emit != nil {
			n.emit(alert)
		}
	}
	return emitted
}
