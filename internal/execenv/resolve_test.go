package execenv

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResolverFallbackWithEmptyPath(t *testing.T) {
	tmp := t.TempDir()
	localBin := filepath.Join(tmp, ".local", "bin")
	if err := os.MkdirAll(localBin, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeBin := filepath.Join(localBin, "oactl")
	if err := os.WriteFile(fakeBin, []byte("#!/bin/sh\necho ok\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	r := &Resolver{
		HomeDir: tmp,
		LookPath: func(string) (string, error) {
			return "", errors.New("empty PATH")
		},
	}

	got, err := r.Resolve("oactl")
	if err != nil {
		t.Fatalf("Resolve(oactl) failed: %v", err)
	}
	if got != fakeBin {
		t.Fatalf("Resolve(oactl) = %q, want %q", got, fakeBin)
	}

	env := r.AugmentedEnv()
	found := false
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") && strings.Contains(kv, localBin) {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("AugmentedEnv did not include %q in PATH", localBin)
	}
}

func TestResolverOverridePrecedence(t *testing.T) {
	tmp := t.TempDir()
	custom := filepath.Join(tmp, "custom-opq")
	if err := os.WriteFile(custom, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	r := &Resolver{
		HomeDir:   tmp,
		Overrides: BinaryOverrides{Opq: custom},
		LookPath: func(string) (string, error) {
			return "/usr/bin/opq", nil
		},
	}

	got, err := r.Resolve("opq")
	if err != nil {
		t.Fatalf("Resolve(opq) failed: %v", err)
	}
	if got != custom {
		t.Fatalf("Resolve(opq) = %q, want %q", got, custom)
	}
}

func TestExecRunnerTimeout(t *testing.T) {
	r := &ExecRunner{}
	_, _, err := r.Run(context.Background(), 50*time.Millisecond, "sh", "-c", "sleep 2")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded, got %v", err)
	}
}
