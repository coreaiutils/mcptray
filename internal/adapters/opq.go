package adapters

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/coreaiutils/mcptray/internal/execenv"
)

// SecretEntry mirrors a row from `opq list --json` (metadata only, never values).
type SecretEntry struct {
	Name      string     `json:"name"`
	Status    string     `json:"status"`
	CreatedAt *time.Time `json:"created_at,omitempty"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

// AuditEntry mirrors a JSONL row from `opq audit --json --tail N`.
type AuditEntry struct {
	Timestamp   string   `json:"ts"`
	Action      string   `json:"action"`
	SecretName  string   `json:"secret,omitempty"`
	SecretNames []string `json:"secrets,omitempty"`
	Caller      string   `json:"caller,omitempty"`
	Message     string   `json:"message,omitempty"`
}

// OpqClient wraps read-only metadata and revocation/prune commands of opq.
// Security invariant: OpqClient MUST NEVER expose or invoke `opq get`.
type OpqClient struct {
	Resolver *execenv.Resolver
	Runner   execenv.Runner
}

func (c *OpqClient) bin() (string, error) {
	return c.Resolver.Resolve("opq")
}

// List invokes `opq list --json` (JSON array).
// Callers MUST invoke this on demand (Vault tab open / Refresh), NEVER on a background timer,
// because `opq list` writes an ActionList entry to opq's audit log on every call.
func (c *OpqClient) List(ctx context.Context) ([]SecretEntry, error) {
	bin, err := c.bin()
	if err != nil {
		return nil, err
	}
	out, _, err := c.Runner.Run(ctx, execenv.ReadTimeout, bin, "list", "--json")
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	var items []SecretEntry
	if err := json.Unmarshal(trimmed, &items); err != nil {
		return nil, fmt.Errorf("parse opq list json: %w", err)
	}
	return items, nil
}

// Audit invokes `opq audit --json --tail N` and decodes its JSONL output line by line.
func (c *OpqClient) Audit(ctx context.Context, tail int) ([]AuditEntry, error) {
	if tail <= 0 {
		tail = 50
	}
	bin, err := c.bin()
	if err != nil {
		return nil, err
	}
	out, _, err := c.Runner.Run(ctx, execenv.ReadTimeout, bin, "audit", "--json", "--tail", fmt.Sprintf("%d", tail))
	if err != nil {
		return nil, err
	}
	var entries []AuditEntry
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e AuditEntry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("parse opq audit jsonl: %w", err)
		}
		entries = append(entries, e)
	}
	if err := sc.Err(); err != nil {
		return entries, err
	}
	return entries, nil
}

// Revoke wipes a secret immediately via `opq revoke <name>`.
func (c *OpqClient) Revoke(ctx context.Context, name string) error {
	bin, err := c.bin()
	if err != nil {
		return err
	}
	_, _, err = c.Runner.Run(ctx, execenv.ActionTimeout, bin, "revoke", name)
	return err
}

// Prune deletes all expired secrets via `opq prune`.
func (c *OpqClient) Prune(ctx context.Context) (string, error) {
	bin, err := c.bin()
	if err != nil {
		return "", err
	}
	out, stderr, err := c.Runner.Run(ctx, execenv.ActionTimeout, bin, "prune")
	if err != nil {
		return "", err
	}
	msg := strings.TrimSpace(string(out))
	if msg == "" {
		msg = strings.TrimSpace(string(stderr))
	}
	return msg, nil
}
