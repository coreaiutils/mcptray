# `mcptray`

Native Linux and macOS system tray / menu bar companion for [`oactl`](https://github.com/coreaiutils/oactl), [`mcpgw`](https://github.com/coreaiutils/mcp-gateway), and [`opq`](https://github.com/coreaiutils/opq), built in pure Go (`CGO_ENABLED=0`) using [`github.com/egoist/mygo`](https://github.com/egoist/mygo) Native UI (no WebView, no Electron, no Node/Bun).

## Screenshots

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/mcptray-ui-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/mcptray-ui-light.png">
  <img alt="mcptray Native UI showing Connections, Gateway, and Vault tabs" src="docs/assets/mcptray-ui-light.png">
</picture>

## Architecture & Data Flow

```text
System Tray / Menu Bar (mygo Native UI, single-instance)
  ├── Connections tab ──(CLI + mygo.WatchFiles)──▶ oactl (~/.config/oactl, ~/.local/state/oactl/meta)
  ├── Gateway tab     ──(UDS dial + CLI + tail)──▶ mcpgw (~/.mcp_gateway/daemon.sock, daemon.log)
  └── Vault tab       ──(on-demand CLI only)─────▶ opq   (list --json, audit --json; NEVER opq get)
```

`mcptray` does not embed `oactl`, `mcpgw`, or `opq` and never holds plaintext secrets. It reads metadata through bounded CLI calls (`15s` reads, `30s` actions, `5m` interactive login), probes `mcpgw`'s Unix Domain Socket (UDS) directly, watches local state directories via `mygo.WatchFiles`, and runs a 60-second in-memory ticker (zero subprocesses) for token Time-To-Live (TTL) countdowns and deduplicated OS notifications.

## Features

- **Connections (`oactl`):** status pills (`active`, `expiring`, `expired`, `revoked`, `missing`), live in-memory TTL countdown, OAuth-only `Login`, token `Refresh` and confirmed `Logout`, plus `Schema` refresh. `Export -> mcpgw` adds missing connections in read-only mode and preserves existing server entries. Doctor displays warnings and failed checks above the active tab.
- **Gateway (`mcpgw`):** live UDS liveness probe (`~/.mcp_gateway/daemon.sock` and read-only `daemon.ro.sock`), server count, call count, token savings percentage, P50/P95 latencies, doctor health, and keyboard-scrollable `daemon.log` tail.
- **Vault (`opq`):** loaded on demand when opening the Vault tab or clicking `Refresh` while on Vault; displays secret status counts, confirmed `Revoke` and `Prune`, and keyboard-scrollable JSON Lines (JSONL) `Audit` tail. Never invokes `opq get`.
- **Native OS Notifications:** deduplicated alerts from `oactl` state when an OAuth token is expiring (`<= 10m`) or requires re-authentication (`expired`, `revoked`, `reauth_required`); clicking opens the panel and triggers `oactl login` on re-authentication alerts.
- **Desktop Integration:** native menu bar flyout on macOS (`LSUIElement: true` in `Info.plist`, monochrome template icon switching to a color alert dot on errors), tray menu + `--window` fallback on Linux, single-instance lock, `Start at Login`, and keyboard shortcuts (`Esc` / `Cmd+W` hide, `Cmd+Q` quit).

## Prerequisites, Configuration & Usage

- **Go 1.27.5+** to build from source.
- Installed companion CLIs: [`oactl`](https://github.com/coreaiutils/oactl), [`mcpgw`](https://github.com/coreaiutils/mcp-gateway) (`v5.0`), and [`opq`](https://github.com/coreaiutils/opq) (`>= 1.5.1`).
- **Binary resolution (GUI launches):** because macOS `.app` bundles and Linux `.desktop` launchers do not inherit shell `PATH`, `mcptray` resolves `oactl`, `mcpgw`, and `opq` from `~/.config/mcptray/config.yaml` (respects `XDG_CONFIG_HOME`), then `PATH`, then `~/.local/share/mise/shims`, `~/.local/bin`, `~/go/bin`, `/opt/homebrew/bin`, and `/usr/local/bin`.

Optional `~/.config/mcptray/config.yaml`:

```yaml
binaries:
  oactl: ~/.local/bin/oactl
  mcpgw: ~/.local/bin/mcpgw
  opq: ~/.local/share/mise/shims/opq
```

Install via Homebrew (macOS `.app` bundle and Linux binary):

```bash
brew install --cask coreaiutils/tap/mcptray
```

Run directly or in standalone window mode (useful on Linux desktops without AppIndicator):

```bash
mcptray            # starts in system tray / menu bar
mcptray --window   # opens directly as a standard window
```

## Build & Verify

```bash
go vet ./...
go tool mygo vet .
go test -race -count=1 ./...
make build
make e2e
go tool mygo build -platform linux/amd64,darwin/universal -skip-dmg
```

## Security Boundaries, Platform Notes & Known Limitations

- **`opq` audit boundary:** background 60-second ticks spawn zero subprocesses and `mcptray` never watches `opq`'s state directory or invokes `opq get`. Opening/refreshing the Vault tab or running `Doctor` invokes `opq list --json` (which appends an `ActionList` audit record in `opq`).
- **Tray `Login` flow scope:** `mcptray` runs `oactl login <name>` without a TTY or `stdin`. This works for browser-based OAuth 2.1 PKCE flows; static secrets (`api-key`/`bearer`/`basic`), `client-credentials`, and headless `device` flows must be run in a terminal via `oactl login <name>`.
- **Cold-start watchers:** `mygo.WatchFiles` watches `~/.config/oactl`, `~/.local/state/oactl/meta`, and `~/.mcp_gateway` only if those directories exist at startup; restart `mcptray` after first-time `oactl` or `mcpgw` setup.
- **`oactl status --json` contract note:** `oactl` currently emits `granted_scopes` and omits `tool_count`, so scopes and tool counts remain hidden in the Connections tab until the JSON field names are aligned in code.
- **Linux tray clicks:** AppIndicator/StatusNotifier on Linux does not deliver primary click coordinates; open the panel via the tray menu (`Open Panel`) or launch with `mcptray --window`.
- **macOS packaging & runtime:** `mcptray` cross-compiles to `darwin/universal` with `CGO_ENABLED=0` (`build/darwin-universal/mcptray.app`). Native macOS notifications (`UNUserNotificationCenter`) require running from the `.app` bundle (unsigned local bundles may require Gatekeeper approval). Install `opq` natively on macOS (`CGO_ENABLED=1` for Apple Keychain; see [`opq`](https://github.com/coreaiutils/opq)).

## Releases

Push a stable tag such as `v0.1.3` to publish the universal macOS app,
Linux AMD64 and ARM64 binaries, and `checksums.txt`. The macOS runner
checks the signature, both architectures, the version and the menu bar flag.
Run the **release** workflow manually or use `mise run release:snapshot`
on macOS to verify packaging without publishing.

GitHub Releases uses the repository's built-in token. After publication,
stable releases optionally update `Casks/mcptray.rb` in
`coreaiutils/homebrew-tap`. Set the Actions secret
`HOMEBREW_TAP_GITHUB_TOKEN` with Contents read/write access to that
repository to enable the update. A missing token skips this step. An update
failure leaves the published release available.
