package adapters

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/coreaiutils/mcptray/internal/execenv"
)

// ConnectionStatus mirrors the JSON output of `oactl status --json`.
type ConnectionStatus struct {
	Name        string     `json:"name"`
	Kind        string     `json:"kind"`
	URL         string     `json:"url"`
	AuthType    string     `json:"auth_type"`
	TokenStatus string     `json:"token_status"`
	ExpiresAt   *time.Time `json:"expires_at,omitempty"`
	Scopes      []string   `json:"scopes,omitempty"`
	Generation  int64      `json:"generation,omitempty"`
	ToolCount   int        `json:"tool_count,omitempty"`
	InvalidAt   *time.Time `json:"invalid_grant_until,omitempty"`
	Error       string     `json:"error,omitempty"`
}

// ToolSummary mirrors `oactl schema tools <name> --json`.
type ToolSummary struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	ReadOnly    bool   `json:"read_only"`
}

// DoctorCheck represents a single check in `oactl doctor --json`.
type DoctorCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// DoctorReport mirrors `oactl doctor --json`.
type DoctorReport struct {
	OK     bool          `json:"ok"`
	Checks []DoctorCheck `json:"checks"`
}

// OactlClient wraps the oactl CLI.
type OactlClient struct {
	Resolver *execenv.Resolver
	Runner   execenv.Runner
}

func (c *OactlClient) bin() (string, error) {
	return c.Resolver.Resolve("oactl")
}

// Status invokes `oactl status --json`.
func (c *OactlClient) Status(ctx context.Context) ([]ConnectionStatus, error) {
	bin, err := c.bin()
	if err != nil {
		return nil, err
	}
	out, _, err := c.Runner.Run(ctx, execenv.ReadTimeout, bin, "status", "--json")
	if err != nil {
		return nil, err
	}
	var items []ConnectionStatus
	if err := json.Unmarshal(out, &items); err != nil {
		return nil, fmt.Errorf("parse oactl status json: %w", err)
	}
	return items, nil
}

// SchemaTools invokes `oactl schema tools <name> --json`.
func (c *OactlClient) SchemaTools(ctx context.Context, name string) ([]ToolSummary, error) {
	bin, err := c.bin()
	if err != nil {
		return nil, err
	}
	out, _, err := c.Runner.Run(ctx, execenv.ReadTimeout, bin, "schema", "tools", name, "--json")
	if err != nil {
		return nil, err
	}
	var tools []ToolSummary
	if err := json.Unmarshal(out, &tools); err != nil {
		return nil, fmt.Errorf("parse oactl schema tools json: %w", err)
	}
	return tools, nil
}

// Doctor invokes `oactl doctor --json`.
func (c *OactlClient) Doctor(ctx context.Context) (*DoctorReport, error) {
	bin, err := c.bin()
	if err != nil {
		return nil, err
	}
	out, _, err := c.Runner.Run(ctx, execenv.ReadTimeout, bin, "doctor", "--json")
	if len(out) > 0 {
		var rep DoctorReport
		if jsonErr := json.Unmarshal(out, &rep); jsonErr == nil {
			return &rep, nil
		}
	}
	if err != nil {
		return nil, err
	}
	return &DoctorReport{OK: true}, nil
}

// Login runs interactive `oactl login <name>` (cancellable via ctx, 5m timeout).
func (c *OactlClient) Login(ctx context.Context, name string) error {
	bin, err := c.bin()
	if err != nil {
		return err
	}
	_, _, err = c.Runner.Run(ctx, execenv.LoginTimeout, bin, "login", name)
	return err
}

// Refresh forces a token refresh via `oactl refresh <name> --force`.
func (c *OactlClient) Refresh(ctx context.Context, name string) error {
	bin, err := c.bin()
	if err != nil {
		return err
	}
	_, _, err = c.Runner.Run(ctx, execenv.ActionTimeout, bin, "refresh", name, "--force")
	return err
}

// Logout revokes and clears tokens via `oactl logout <name>`.
func (c *OactlClient) Logout(ctx context.Context, name string) error {
	bin, err := c.bin()
	if err != nil {
		return err
	}
	_, _, err = c.Runner.Run(ctx, execenv.ActionTimeout, bin, "logout", name)
	return err
}

// SchemaRefresh refreshes the cached IR/SDL/MCP catalog via `oactl schema refresh <name>`.
func (c *OactlClient) SchemaRefresh(ctx context.Context, name string) error {
	bin, err := c.bin()
	if err != nil {
		return err
	}
	_, _, err = c.Runner.Run(ctx, execenv.ActionTimeout, bin, "schema", "refresh", name)
	return err
}

// ExportMCPGW merges connections into mcpgw's gateway_manifest.yaml via `oactl export mcpgw --write`.
func (c *OactlClient) ExportMCPGW(ctx context.Context) error {
	bin, err := c.bin()
	if err != nil {
		return err
	}
	_, _, err = c.Runner.Run(ctx, execenv.ActionTimeout, bin, "export", "mcpgw", "--write")
	return err
}
