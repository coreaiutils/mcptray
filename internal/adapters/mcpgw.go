package adapters

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/coreaiutils/mcptray/internal/execenv"
)

const daemonDialTimeout = 500 * time.Millisecond

// DaemonState describes live reachability of mcpgw's UDS sockets.
type DaemonState struct {
	Running         bool
	ReadOnlyRunning bool
	SocketPath      string
	ROSocketPath    string
}

// GatewayStats mirrors `mcpgw stats --json`.
type GatewayStats struct {
	Since              string         `json:"since"`
	TotalCalls         int64          `json:"total_calls"`
	TotalUpstreamRPCs  int64          `json:"total_upstream_rpcs"`
	CacheHits          int64          `json:"cache_hits"`
	BlobOffloads       int64          `json:"blob_offloads"`
	TokensSaved        int64          `json:"tokens_saved"`
	TokensSavedPct     float64        `json:"tokens_saved_pct"`
	P50WallMS          float64        `json:"p50_wall_ms"`
	P95WallMS          float64        `json:"p95_wall_ms"`
	AvgWallMS          float64        `json:"avg_wall_ms"`
	ErrorCount         int64          `json:"error_count"`
	CallsByTool        map[string]int `json:"calls_by_tool"`
}

// GatewayDoctor mirrors `mcpgw doctor --json`.
type GatewayDoctor struct {
	Healthy             bool   `json:"healthy"`
	ManifestPath        string `json:"manifest_path"`
	ManifestValid       bool   `json:"manifest_valid"`
	Servers             int    `json:"servers"`
	IndexedTools        int    `json:"indexed_tools"`
	GatewaySchemaTokens int    `json:"gateway_schema_tokens"`
}

// McpgwClient wraps mcpgw CLI queries and direct UDS/log inspection.
type McpgwClient struct {
	Resolver   *execenv.Resolver
	Runner     execenv.Runner
	GatewayDir string // defaults to ~/.mcp_gateway
}

func (c *McpgwClient) dir() string {
	if c.GatewayDir != "" {
		return c.GatewayDir
	}
	home := ""
	if c.Resolver != nil {
		home = c.Resolver.HomeDir
	}
	if home == "" {
		home, _ = os.UserHomeDir()
	}
	return filepath.Join(home, ".mcp_gateway")
}

// DaemonStatus checks actual UDS socket liveness via net.DialTimeout (500ms)
// rather than trusting potentially stale daemon.pid files.
func (c *McpgwClient) DaemonStatus() DaemonState {
	dir := c.dir()
	sock := filepath.Join(dir, "daemon.sock")
	roSock := filepath.Join(dir, "daemon.ro.sock")
	return DaemonState{
		Running:         probeUnixSocket(sock),
		ReadOnlyRunning: probeUnixSocket(roSock),
		SocketPath:      sock,
		ROSocketPath:    roSock,
	}
}

func probeUnixSocket(path string) bool {
	conn, err := net.DialTimeout("unix", path, daemonDialTimeout)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
}

// Stats invokes `mcpgw stats --json`.
func (c *McpgwClient) Stats(ctx context.Context) (*GatewayStats, error) {
	bin, err := c.Resolver.Resolve("mcpgw")
	if err != nil {
		return nil, err
	}
	out, _, err := c.Runner.Run(ctx, execenv.ReadTimeout, bin, "stats", "--json")
	if err != nil {
		return nil, err
	}
	var st GatewayStats
	if err := json.Unmarshal(out, &st); err != nil {
		return nil, fmt.Errorf("parse mcpgw stats json: %w", err)
	}
	return &st, nil
}

// Doctor invokes `mcpgw doctor --json`.
func (c *McpgwClient) Doctor(ctx context.Context) (*GatewayDoctor, error) {
	bin, err := c.Resolver.Resolve("mcpgw")
	if err != nil {
		return nil, err
	}
	out, _, err := c.Runner.Run(ctx, execenv.ReadTimeout, bin, "doctor", "--json")
	var report *GatewayDoctor
	if json.Unmarshal(out, &report) != nil || report == nil {
		return nil, fmt.Errorf("invalid mcpgw doctor report")
	}
	if err != nil && report.Healthy {
		return nil, err
	}
	return report, nil
}

// TailLog returns up to maxLines trailing lines from ~/.mcp_gateway/daemon.log.
func (c *McpgwClient) TailLog(maxLines int) ([]string, error) {
	if maxLines <= 0 {
		maxLines = 200
	}
	logPath := filepath.Join(c.dir(), "daemon.log")
	f, err := os.Open(logPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer func() { _ = f.Close() }()

	ring := make([]string, 0, maxLines)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if len(ring) < maxLines {
			ring = append(ring, line)
		} else {
			copy(ring, ring[1:])
			ring[len(ring)-1] = line
		}
	}
	if err := sc.Err(); err != nil {
		return ring, err
	}
	return ring, nil
}
