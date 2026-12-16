package adapters

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAddConnections(t *testing.T) {
	path := filepath.Join(t.TempDir(), "gateway_manifest.yaml")
	const original = `version: "5.0"
policy: {read_only: true}
upstream_servers:
  gitlab:
    command: /local/oactl # keep this
    args: ["--opq-bin=/local/proxy", "serve", "gitlab", "--read-only"]
    cache_ttl: 0s
  local: {command: /local/search}
`
	const incoming = `version: "5.0"
upstream_servers:
  gitlab: {command: oactl, args: [serve, gitlab]}
  docs: {command: /local/oactl, args: [serve, docs, --read-only]}
`
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write(original)
	if err := addConnections(path, []byte(incoming)); err != nil {
		t.Fatal(err)
	}
	merged := read()
	for _, part := range []string{"# keep this", "--opq-bin=/local/proxy", "/local/search", "read_only: true", "cache_ttl: 0s", "docs:"} {
		if !strings.Contains(merged, part) {
			t.Fatalf("lost %s", part)
		}
	}
	if strings.Count(merged, "--read-only") != 2 {
		t.Fatal("lost read-only flag")
	}
	if err := addConnections(path, []byte(incoming)); err != nil || read() != merged {
		t.Fatal("repeat export changed file", err)
	}
	for _, bad := range []string{"", "upstream_servers: [", "upstream_servers: []", original + "---\nother: true"} {
		write(bad)
		if err := addConnections(path, []byte(incoming)); err == nil || read() != bad {
			t.Fatal("invalid manifest modified")
		}
	}
}
