package adapters

import (
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/coreaiutils/mcptray/internal/execenv"
)

func writeFakeBin(t *testing.T, dir, name, script string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestOpqAdapterListAuditAndNeverCallsGet(t *testing.T) {
	tmp := t.TempDir()
	callLog := filepath.Join(tmp, "opq-calls.log")
	opqBin := writeFakeBin(t, tmp, "opq", `
echo "$@" >> `+callLog+`
case "$1" in
  list)
    cat <<'EOF'
[
  {"name":"oactl.cloudflare.access_token","status":"active","expires_at":"2027-01-01T00:00:00Z"},
  {"name":"old_key","status":"expired"}
]
EOF
    ;;
  audit)
    cat <<'EOF'
{"ts":"2026-12-14T20:00:00Z","action":"set","secret":"oactl.cloudflare.access_token","caller":"cli"}
{"ts":"2026-12-14T20:01:00Z","action":"exec_inject","secret":"oactl.cloudflare.access_token","caller":"cli"}
EOF
    ;;
  revoke)
    exit 0
    ;;
  prune)
    echo "pruned 1 expired secret"
    ;;
  get)
    echo "FORBIDDEN" >&2
    exit 99
    ;;
esac
`)

	res := &execenv.Resolver{Overrides: execenv.BinaryOverrides{Opq: opqBin}}
	client := &OpqClient{Resolver: res, Runner: &execenv.ExecRunner{Resolver: res}}

	ctx := context.Background()
	secrets, err := client.List(ctx)
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(secrets) != 2 || secrets[0].Status != "active" || secrets[1].Status != "expired" {
		t.Fatalf("unexpected secrets: %+v", secrets)
	}

	audit, err := client.Audit(ctx, 50)
	if err != nil {
		t.Fatalf("Audit JSONL: %v", err)
	}
	if len(audit) != 2 || audit[0].Action != "set" || audit[1].Action != "exec_inject" {
		t.Fatalf("unexpected audit entries: %+v", audit)
	}

	if err := client.Revoke(ctx, "old_key"); err != nil {
		t.Fatalf("Revoke: %v", err)
	}
	msg, err := client.Prune(ctx)
	if err != nil || !strings.Contains(msg, "pruned") {
		t.Fatalf("Prune = (%q, %v)", msg, err)
	}

	rawCalls, err := os.ReadFile(callLog)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(rawCalls)), "\n") {
		if strings.HasPrefix(line, "get ") || line == "get" {
			t.Fatalf("security violation: opq get was invoked: %q", line)
		}
	}
}

func TestMcpgwDaemonSocketProbeAndLogTail(t *testing.T) {
	tmp := t.TempDir()
	sockPath := filepath.Join(tmp, "daemon.sock")
	roSockPath := filepath.Join(tmp, "daemon.ro.sock")

	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		t.Fatalf("listen unix: %v", err)
	}
	defer func() { _ = ln.Close() }()

	// Create a stale (non-listening) file for daemon.ro.sock to ensure probe rejects stale sockets.
	if err := os.WriteFile(roSockPath, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(tmp, "daemon.log"), []byte("line1\nline2\nline3\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	client := &McpgwClient{GatewayDir: tmp}
	st := client.DaemonStatus()
	if !st.Running {
		t.Fatalf("expected daemon.sock Running=true")
	}
	if st.ReadOnlyRunning {
		t.Fatalf("expected stale daemon.ro.sock ReadOnlyRunning=false")
	}

	lines, err := client.TailLog(2)
	if err != nil {
		t.Fatalf("TailLog: %v", err)
	}
	if len(lines) != 2 || lines[0] != "line2" || lines[1] != "line3" {
		t.Fatalf("TailLog(2) = %v, want [line2 line3]", lines)
	}
}

func TestOactlAdapterStatusAndExport(t *testing.T) {
	tmp := t.TempDir()
	oactlBin := writeFakeBin(t, tmp, "oactl", `
case "$1" in
  status)
    cat <<'EOF'
[{"name":"cloudflare","kind":"mcp","url":"https://mcp.cloudflare.com/mcp","auth_type":"oauth2","token_status":"active","generation":2,"tool_count":12}]
EOF
    ;;
  doctor)
    echo '{"ok":true,"checks":[{"name":"opq_version","status":"ok","message":"1.5.1"}]}'
    ;;
  export)
    test "$2 $3 $4 $5 $6" = "mcpgw --stdout --read-only --command $0" || exit 1
    echo 'version: "5.0"
upstream_servers:
  cloudflare: {command: oactl, args: [serve, cloudflare, --read-only]}'
    ;;
  refresh|logout|login|schema)
    exit 0
    ;;
esac
`)

	res := &execenv.Resolver{HomeDir: tmp, Overrides: execenv.BinaryOverrides{Oactl: oactlBin}}
	client := &OactlClient{Resolver: res, Runner: &execenv.ExecRunner{Resolver: res}}
	ctx := context.Background()

	items, err := client.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(items) != 1 || items[0].Name != "cloudflare" || items[0].ToolCount != 12 {
		t.Fatalf("unexpected items: %+v", items)
	}
	doc, err := client.Doctor(ctx)
	if err != nil || !doc.OK {
		t.Fatalf("Doctor = (%+v, %v)", doc, err)
	}
	if err := client.ExportMCPGW(ctx); err != nil {
		t.Fatalf("ExportMCPGW: %v", err)
	}
}
