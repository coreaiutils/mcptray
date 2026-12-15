package execenv

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	// ReadTimeout bounds read-only CLI queries (covers oactl status fan-out + keyring unlock).
	ReadTimeout = 15 * time.Second
	// ActionTimeout bounds mutating CLI operations (refresh, logout, revoke, prune, export).
	ActionTimeout = 30 * time.Second
	// LoginTimeout bounds interactive OAuth browser/device login flows.
	LoginTimeout = 5 * time.Minute
)

// Config holds optional user overrides stored in ~/.config/mcptray/config.yaml.
type Config struct {
	Binaries BinaryOverrides `yaml:"binaries,omitempty"`
}

// BinaryOverrides allows pinning explicit binary paths for GUI launches.
type BinaryOverrides struct {
	Oactl string `yaml:"oactl,omitempty"`
	Mcpgw string `yaml:"mcpgw,omitempty"`
	Opq   string `yaml:"opq,omitempty"`
}

// Resolver locates companion CLI binaries in both shell and GUI environments
// (macOS .app bundles and Linux .desktop launchers where shell PATH is absent).
type Resolver struct {
	HomeDir   string
	Overrides BinaryOverrides
	ExtraDirs []string
	LookPath  func(file string) (string, error)
}

// NewResolver constructs a Resolver using default home directories and any
// overrides present in ~/.config/mcptray/config.yaml.
func NewResolver() *Resolver {
	home, _ := os.UserHomeDir()
	cfg := loadConfigOrEmpty(home)
	return &Resolver{
		HomeDir:   home,
		Overrides: cfg.Binaries,
		LookPath:  exec.LookPath,
	}
}

func loadConfigOrEmpty(home string) Config {
	cfgDir := os.Getenv("XDG_CONFIG_HOME")
	if cfgDir == "" && home != "" {
		cfgDir = filepath.Join(home, ".config")
	}
	if cfgDir == "" {
		return Config{}
	}
	data, err := os.ReadFile(filepath.Join(cfgDir, "mcptray", "config.yaml"))
	if err != nil {
		return Config{}
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return Config{}
	}
	return cfg
}

// Resolve locates name ("oactl", "mcpgw", or "opq") checking explicit overrides,
// LookPath, and well-known user/Homebrew/mise binary directories.
func (r *Resolver) Resolve(name string) (string, error) {
	if override := r.overrideFor(name); override != "" {
		expanded := expandHome(override, r.HomeDir)
		if isExecutable(expanded) {
			return expanded, nil
		}
		return "", fmt.Errorf("configured %s binary %q is not executable", name, expanded)
	}

	lookPath := r.LookPath
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	if p, err := lookPath(name); err == nil && p != "" {
		return p, nil
	}

	for _, dir := range r.searchDirs() {
		candidate := filepath.Join(dir, name)
		if isExecutable(candidate) {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("binary %q not found in PATH or standard directories", name)
}

// AugmentedEnv returns os.Environ() with standard binary directories appended to PATH
// so child CLIs (e.g. oactl invoking opq) can find each other even under a macOS .app
// or Linux .desktop launch with minimal PATH.
func (r *Resolver) AugmentedEnv() []string {
	env := os.Environ()
	dirs := r.searchDirs()
	if len(dirs) == 0 {
		return env
	}

	var curPath string
	pathIdx := -1
	for i, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			curPath = strings.TrimPrefix(kv, "PATH=")
			pathIdx = i
			break
		}
	}

	existing := make(map[string]struct{})
	for _, part := range filepath.SplitList(curPath) {
		if part != "" {
			existing[part] = struct{}{}
		}
	}

	additions := make([]string, 0, len(dirs))
	for _, d := range dirs {
		if _, ok := existing[d]; !ok {
			existing[d] = struct{}{}
			additions = append(additions, d)
		}
	}
	if len(additions) == 0 {
		return env
	}

	parts := make([]string, 0, len(additions)+1)
	if curPath != "" {
		parts = append(parts, curPath)
	}
	parts = append(parts, additions...)
	newPath := "PATH=" + strings.Join(parts, string(os.PathListSeparator))

	out := make([]string, len(env))
	copy(out, env)
	if pathIdx >= 0 {
		out[pathIdx] = newPath
	} else {
		out = append(out, newPath)
	}
	return out
}

func (r *Resolver) overrideFor(name string) string {
	switch name {
	case "oactl":
		return strings.TrimSpace(r.Overrides.Oactl)
	case "mcpgw":
		return strings.TrimSpace(r.Overrides.Mcpgw)
	case "opq":
		return strings.TrimSpace(r.Overrides.Opq)
	default:
		return ""
	}
}

func (r *Resolver) searchDirs() []string {
	var dirs []string
	dirs = append(dirs, r.ExtraDirs...)
	if r.HomeDir != "" {
		dirs = append(dirs,
			filepath.Join(r.HomeDir, ".local", "share", "mise", "shims"),
			filepath.Join(r.HomeDir, ".local", "bin"),
			filepath.Join(r.HomeDir, "go", "bin"),
		)
	}
	dirs = append(dirs, "/opt/homebrew/bin", "/usr/local/bin")
	return dirs
}

func expandHome(p, home string) string {
	if home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return filepath.Join(home, p[2:])
	}
	return p
}

func isExecutable(path string) bool {
	info, err := os.Stat(path)
	if err != nil || info.IsDir() {
		return false
	}
	return info.Mode()&0o111 != 0
}

// Runner executes external CLI commands with bounded timeouts and augmented PATH.
type Runner interface {
	Run(ctx context.Context, timeout time.Duration, bin string, args ...string) (stdout, stderr []byte, err error)
}

// ExecRunner is the default os/exec-backed Runner.
type ExecRunner struct {
	Resolver *Resolver
}

// Run executes bin with args under a deadline bounded by timeout.
func (e *ExecRunner) Run(ctx context.Context, timeout time.Duration, bin string, args ...string) ([]byte, []byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	runCtx := ctx
	var cancel context.CancelFunc
	if timeout > 0 {
		runCtx, cancel = context.WithTimeout(ctx, timeout)
		defer cancel()
	}

	cmd := exec.CommandContext(runCtx, bin, args...)
	if e.Resolver != nil {
		cmd.Env = e.Resolver.AugmentedEnv()
	}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err != nil {
		if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
			return stdout.Bytes(), stderr.Bytes(), fmt.Errorf("%s %s timed out after %s: %w", filepath.Base(bin), strings.Join(args, " "), timeout, context.DeadlineExceeded)
		}
		if errors.Is(runCtx.Err(), context.Canceled) {
			return stdout.Bytes(), stderr.Bytes(), context.Canceled
		}
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return stdout.Bytes(), stderr.Bytes(), fmt.Errorf("%s: %w (%s)", filepath.Base(bin), err, msg)
		}
		return stdout.Bytes(), stderr.Bytes(), fmt.Errorf("%s: %w", filepath.Base(bin), err)
	}
	return stdout.Bytes(), stderr.Bytes(), nil
}
