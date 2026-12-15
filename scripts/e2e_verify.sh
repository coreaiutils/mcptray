#!/usr/bin/env bash
set -euo pipefail

# Permanent, hermetic End-to-End verification harness for mcptray + oactl + mcpgw + opq.
# Runs entirely in isolated temporary XDG/gateway directories; never mutates user config.

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
MCPTRAY_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
OACTL_DIR="${OACTL_DIR:-/home/alexrios/dev/oactl}"

PASS=0
FAIL=0
check() {
  local label="$1"
  shift
  if "$@"; then
    echo "  [PASS] $label"
    PASS=$((PASS + 1))
  else
    echo "  [FAIL] $label" >&2
    FAIL=$((FAIL + 1))
    return 1
  fi
}

echo "=== 1. Static Analysis, Unit/Race Tests & Packaging ==="
cd "$MCPTRAY_DIR"
check "mcptray go vet" go vet ./...
check "mcptray mygo vet" go tool mygo vet .
check "mcptray go test -race" go test -race -count=1 ./...
check "mcptray mygo build (linux/amd64 + darwin/universal)" go tool mygo build -platform linux/amd64,darwin/universal -skip-dmg
check "darwin Info.plist has LSUIElement=true" grep -q "<key>LSUIElement</key>" build/darwin-universal/mcptray.app/Contents/Info.plist
check "darwin universal Mach-O binary exists" test -x build/darwin-universal/mcptray.app/Contents/MacOS/mcptray

if [ -d "$OACTL_DIR" ]; then
  cd "$OACTL_DIR"
  check "oactl go vet" go vet ./...
  check "oactl go test -race" go test -race -count=1 ./...
  check "oactl darwin/arm64 cross-compile" env CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -o /dev/null ./cmd/oactl
fi

OACTL_BIN="$(command -v oactl || echo "$OACTL_DIR/bin/oactl")"
MCPGW_BIN="$(command -v mcpgw)"
OPQ_BIN="$(command -v opq)"
MCPTRAY_BIN="$MCPTRAY_DIR/build/linux-amd64/mcptray"

echo ""
echo "=== 2. Isolated Multi-Protocol E2E (oactl + mcpgw: OpenAPI + GraphQL + OAuth MCP) ==="
TMP="$(mktemp -d /tmp/mcptray-e2e.XXXXXX)"
MOCK_PID=""
cleanup() {
  if [ -n "$MOCK_PID" ]; then
    kill "$MOCK_PID" 2>/dev/null || true
    wait "$MOCK_PID" 2>/dev/null || true
  fi
  rm -rf "$TMP"
}
trap cleanup EXIT

export XDG_CONFIG_HOME="$TMP/config"
export XDG_STATE_HOME="$TMP/state"
export XDG_CACHE_HOME="$TMP/cache"

# Start local mock OpenAPI + GraphQL + 401 OAuth MCP server
PORT_FILE="$TMP/mock.port"
DELETE_LOG="$TMP/delete.hits"
python3 - "$PORT_FILE" "$DELETE_LOG" <<'PYEOF' &
import http.server, json, sys, urllib.parse

port_file, delete_log = sys.argv[1], sys.argv[2]

OPENAPI_SPEC = {
    "openapi": "3.0.3",
    "info": {"title": "E2E Demo API", "version": "1.0.0"},
    "paths": {
        "/items/{id}": {
            "get": {
                "operationId": "getItem",
                "summary": "Fetch item by ID",
                "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}],
                "responses": {"200": {"description": "OK"}}
            },
            "delete": {
                "operationId": "deleteItem",
                "summary": "Delete item by ID",
                "parameters": [{"name": "id", "in": "path", "required": True, "schema": {"type": "string"}}],
                "responses": {"200": {"description": "Deleted"}}
            }
        }
    }
}

INTROSPECTION = {
    "data": {
        "__schema": {
            "queryType": {"name": "Query"},
            "mutationType": {"name": "Mutation"},
            "types": [
                {
                    "kind": "OBJECT", "name": "Query",
                    "fields": [{"name": "ping", "args": [], "type": {"kind": "SCALAR", "name": "String"}}]
                },
                {
                    "kind": "OBJECT", "name": "Mutation",
                    "fields": [{"name": "wipe", "args": [], "type": {"kind": "SCALAR", "name": "Boolean"}}]
                },
                {"kind": "SCALAR", "name": "String"},
                {"kind": "SCALAR", "name": "Boolean"}
            ]
        }
    }
}

class Handler(http.server.BaseHTTPRequestHandler):
    def log_message(self, *args): pass
    def send_json(self, code, obj, extra_headers=None):
        body = json.dumps(obj).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        if extra_headers:
            for k, v in extra_headers.items():
                self.send_header(k, v)
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        if self.path == "/openapi.json":
            self.send_json(200, OPENAPI_SPEC)
        elif self.path.startswith("/items/"):
            item_id = urllib.parse.unquote(self.path[len("/items/"):])
            self.send_json(200, {"id": item_id, "name": "widget-" + item_id})
        elif self.path == "/oauth-mcp":
            self.send_json(401, {"error": "unauthorized"}, {"WWW-Authenticate": 'Bearer error="invalid_token"'})
        else:
            self.send_json(404, {"error": "not found"})

    def do_DELETE(self):
        with open(delete_log, "a") as f:
            f.write(self.path + "\n")
        self.send_json(200, {"deleted": True})

    def do_POST(self):
        length = int(self.headers.get("Content-Length", "0"))
        raw = self.rfile.read(length) if length else b"{}"
        if self.path == "/graphql":
            req = json.loads(raw.decode() or "{}")
            q = req.get("query", "")
            if "__schema" in q:
                self.send_json(200, INTROSPECTION)
            elif "mutation" in q:
                self.send_json(200, {"data": {"wipe": True}})
            else:
                self.send_json(200, {"data": {"ping": "pong"}})
        elif self.path == "/oauth-mcp":
            self.send_json(401, {"error": "unauthorized"}, {"WWW-Authenticate": 'Bearer error="invalid_token"'})
        else:
            self.send_json(404, {"error": "not found"})

srv = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Handler)
with open(port_file, "w") as f:
    f.write(str(srv.server_address[1]))
srv.serve_forever()
PYEOF
MOCK_PID=$!

for _ in $(seq 1 30); do
  [ -s "$PORT_FILE" ] && break
  sleep 0.1
done
PORT="$(cat "$PORT_FILE")"
BASE="http://127.0.0.1:$PORT"

check "oactl add openapi" "$OACTL_BIN" add demo_rest --kind openapi --url "$BASE" --spec "$BASE/openapi.json" --auth none
check "oactl add graphql" "$OACTL_BIN" add demo_gql --kind graphql --url "$BASE/graphql" --auth none
check "oactl add oauth mcp" "$OACTL_BIN" add demo_oauth --kind mcp --url "$BASE/oauth-mcp" --auth oauth2

check "oactl schema refresh openapi" "$OACTL_BIN" schema refresh demo_rest
check "oactl schema refresh graphql" "$OACTL_BIN" schema refresh demo_gql

# Verify OpenAPI ToolAnnotations + GraphQL read-only AST enforcement + Path Traversal rejection
check "openapi path traversal rejected" bash -c "! \"$OACTL_BIN\" call demo_rest get_item --arg id=../../etc/passwd >/dev/null 2>&1"
check "graphql mutation rejected in query tool" bash -c "! \"$OACTL_BIN\" call demo_gql query --arg 'query=mutation { wipe }' >/dev/null 2>&1"
check "openapi GET call succeeds" bash -c "\"$OACTL_BIN\" call demo_rest get_item --arg id=42 --json | grep -q 'widget-42'"
check "graphql query call succeeds" bash -c "\"$OACTL_BIN\" call demo_gql query --arg 'query={ ping }' --json | grep -q 'pong'"

# Export to mcpgw manifest preserving manual comments & overrides
MANIFEST="$TMP/gateway_manifest.yaml"
cat > "$MANIFEST" <<'EOF'
# operator comment must survive merge
version: "5.0"
upstream_servers:
  demo_rest:
    transport: stdio
    mode: live
    command: old-cmd
    policy: dry_run_only
EOF

check "oactl export mcpgw --write" "$OACTL_BIN" export mcpgw demo_rest demo_gql demo_oauth --command "$OACTL_BIN" --write --manifest "$MANIFEST"
check "export preserves comment" grep -q "# operator comment must survive merge" "$MANIFEST"
check "export preserves manual policy override" grep -q "policy: dry_run_only" "$MANIFEST"

# Real mcpgw doctor --live across all 3 upstreams (including unauthenticated OAuth MCP -> zero crash-loop!)
check "mcpgw doctor --live healthy" bash -c "\"$MCPGW_BIN\" doctor --manifest \"$MANIFEST\" --live --timeout 15s --json | grep -q '\"healthy\": true'"

# Real mcpgw Code-Mode serve: search_tools + mcp.parallel (OpenAPI + GraphQL) + dry_run on DELETE
python3 - "$MCPGW_BIN" "$MANIFEST" "$DELETE_LOG" <<'PYEOF'
import json, os, subprocess, sys

mcpgw, manifest, delete_log = sys.argv[1], sys.argv[2], sys.argv[3]
proc = subprocess.Popen(
    [mcpgw, "serve", "--manifest", manifest, "--transport", "stdio"],
    stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
)
def rpc(req):
    proc.stdin.write(json.dumps(req) + "\n")
    proc.stdin.flush()
    if "id" not in req:
        return None
    return json.loads(proc.stdout.readline())

init = rpc({"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"e2e","version":"1.0"}}})
assert init["result"]["serverInfo"]["name"] == "mcpgw", init
rpc({"jsonrpc":"2.0","method":"notifications/initialized","params":{}})

# Parallel read across OpenAPI + GraphQL
ex = rpc({"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"execute","arguments":{"code":"""
const [item, gql] = mcp.parallel([
  { call: "demo_rest.get_item", args: { id: "7" } },
  { call: "demo_gql.query", args: { query: "{ ping }" } }
]);
return { item, gql };
"""}}})
txt = ex["result"]["content"][0]["text"]
assert "widget-7" in txt and "pong" in txt, txt

# dry_run on DELETE must NOT reach upstream DELETE handler
dr = rpc({"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"execute","arguments":{"dry_run":True,"code":"""
return mcp.demo_rest.delete_item({ id: "7" });
"""}}})
dr_txt = dr["result"]["content"][0]["text"]
assert "dry_run" in dr_txt, dr_txt
assert not os.path.exists(delete_log), "DELETE reached upstream during dry_run!"

proc.stdin.close()
proc.wait(timeout=5)
PYEOF
check "mcpgw Code-Mode parallel + dry_run verified" true

echo ""
echo "=== 3. Real GUI / Single-Instance Smoke Test (mcptray) ==="
if [ -n "${DISPLAY:-}" ] || [ -n "${WAYLAND_DISPLAY:-}" ]; then
  "$MCPTRAY_BIN" --window >"$TMP/mcptray.log" 2>&1 &
  TRAY_PID=$!
  sleep 1.2
  if kill -0 "$TRAY_PID" 2>/dev/null; then
    echo "  [PASS] mcptray --window stayed alive on display"
    PASS=$((PASS + 1))
    # Second instance must exit 0 immediately via RequestSingleInstanceLock
    if timeout 3 "$MCPTRAY_BIN" --window >/dev/null 2>&1; then
      echo "  [PASS] second mcptray instance exited cleanly (single-instance lock)"
      PASS=$((PASS + 1))
    else
      echo "  [FAIL] second mcptray instance did not exit cleanly" >&2
      FAIL=$((FAIL + 1))
    fi
    kill "$TRAY_PID" 2>/dev/null || true
    wait "$TRAY_PID" 2>/dev/null || true
  else
    echo "  [FAIL] mcptray --window exited prematurely: $(cat "$TMP/mcptray.log")" >&2
    FAIL=$((FAIL + 1))
  fi
else
  echo "  [SKIP] No DISPLAY/WAYLAND_DISPLAY — GUI window smoke test skipped (covered by headless mygo/ui.NewTester)"
fi

echo ""
echo "=== E2E Summary: PASS=$PASS FAIL=$FAIL ==="
[ "$FAIL" -eq 0 ]
