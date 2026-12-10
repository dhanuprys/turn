# Turn (`activator`) — macOS Terminal Workspace Engine

`turn` is a Go-based workspace launcher, multi-service orchestrator, and port manager tailored for macOS. It parses declarative YAML configs, audits network sockets and process trees via a point-in-time snapshot, opens service stacks across macOS Terminal tabs in a single AppleScript batch, safely stops workspace-owned processes, and redirects the caller's shell to the workspace root.

Repository: **https://github.com/dhanuprys/turn**

---

## Architecture & Project Structure

```text
/Users/dhanu/DevSpace/activator/
├── .github/
│   ├── dependabot.yml         # Weekly gomod & github-actions updates
│   ├── pull_request_template.md
│   └── workflows/
│       ├── test.yml           # CI: lint + race-enabled tests on macOS + Linux
│       └── release.yml        # CD: tag/ancestry/test gate + darwin/arm64 & amd64 release
├── .githooks/
│   ├── pre-commit             # Blocks personal configs in configs/, checks gofmt & bash -n
│   └── pre-push               # Validates SemVer tags & runs go vet + go test
├── Makefile                   # build, lint, test, test-race, check, hooks, release
├── bin/
│   └── turn                   # Compiled Go binary (git-ignored)
├── cmd/turn/
│   ├── main.go                # CLI entrypoint (urfave/cli/v2), single-source command registry & init generator
│   └── main_test.go
├── internal/
│   ├── config/
│   │   ├── types.go           # Workspace and Service models (including Service.ID & TotalServices)
│   │   ├── loader.go          # Multi-directory discovery, path expansion, legacy migration
│   │   ├── filter.go          # Selective service matching (ID, name, slug, dir, port)
│   │   ├── settings.go        # Global settings, port_allocation, restricted_ports, auto_update
│   │   └── *_test.go
│   ├── launcher/
│   │   ├── applescript.go     # Pre-flight audit & single-batch osascript generator/executor
│   │   └── applescript_test.go
│   ├── port/
│   │   ├── scanner.go         # Point-in-time Snapshot (lsof + ps), process attribution, StopWorkspace
│   │   ├── allocator.go       # Safe port allocator & consecutive range finder
│   │   └── *_test.go
│   ├── updater/               # Git fast-forward / GitHub release binary updater & background checker
│   ├── uninstaller/           # Shell rc cleaner & binary/config uninstaller
│   └── ui/                    # ANSI cards, tables, YAML inspector, examples, AI snippet generator
├── configs/examples/          # Committed public templates (fullstack.yaml, microservices.yaml)
├── turn.sh                    # Universal Zsh/Bash bootstrap & binary auto-build/download
├── README.md
└── AGENTS.md
```

> **Important**: Personal workspace configs live in `~/.config/turn/projects/` (outside the repo) and are git-ignored inside `configs/` so they never leak into git.

---

## Canonical Command Reference

Use only the canonical command names below (no aliases):

| Command | Description |
|---|---|
| `turn on <workspace> [service...]` | Boot all or selected services in Terminal tabs and `cd` to workspace root (`turn <workspace>` is shorthand). Flags: `-w`/`--new-window`, `-s`/`--service`, `--skip-active`, `--dry-run`, `--config-dir`. |
| `turn off <workspace> [service...]` | Stop active workspace-owned processes (`SIGTERM` → `SIGKILL`). Flags: `-s`/`--service`, `-f`/`--force`, `--config-dir`. |
| `turn check <workspace> [service...]` | Audit port status (`● RUNNING`, `✖ CONFLICT`, `⚠ COLLISION`, `⚠ RESTRICTED`, `○ FREE`) for a workspace or selected services. |
| `turn ports` | Global port allocation map & listener table across all workspaces. Pass `--conflicts` (`-c`) to filter to collisions/duplicates/restricted ports. |
| `turn list` | List registered workspaces. Pass `--raw` for one-per-line keys or `--services <ws>` for service identifiers. Pass `--validate` to check each workspace's configured directory exists on disk and report missing/invalid paths. |
| `turn show <workspace>` | Inspect YAML config with line numbers, or `--raw`, `--path`, `--json`. |
| `turn next-port` | Allocate conflict-free port(s) from `20000–29999`. Flags: `-n`/`--count`, `-c`/`--consecutive`, `-s`/`--start`, `-r`/`--range`, `--json`, `-q`/`--quiet`. |
| `turn snippet <workspace>` | Generate AI agent Markdown block (`<!-- turn:start -->` ... `<!-- turn:end -->`). Flags: `-w`/`--write`, `-f`/`--file`, `-c`/`--clipboard`, `--stdout`. |
| `turn example [name]` | View or copy starter templates (`--copy`, `--as`, `--force`, `--all`, `--list`). |
| `turn config` | Open `~/.config/turn` in editor (`$EDITOR`, `agy-ide`, `code`, or `open`), creating starter `settings.yaml` if absent. |
| `turn update` | Update Turn (`--check`/`-c`, `--force`/`-f`). |
| `turn init` | Emit `turn()` shell wrapper and Zsh/Bash completions dynamically from `app.Commands`. |
| `turn uninstall` | Clean shell rc profiles and remove binaries (`--purge`, `--yes`, `--dry-run`). |

To list registered personal workspaces and active ports at runtime, run `turn list` or `turn ports`.

---

## Core Engine Highlights

1. **Single-Source CLI Registry (`cmd/turn/main.go`)**:
   - `buildApp()` defines the 13 canonical commands once; `runInit(app.Commands)` generates the shell `turn()` wrapper and Zsh/Bash completions directly from `app.Commands`.
   - `parseWorkspaceAndServices` and `parseTrailingArgs` handle flags placed after positional arguments and reject unknown or dangling flags.
2. **Point-in-Time Socket & Process Snapshot (`internal/port/scanner.go`)**:
   - `NewSnapshot()` captures all TCP listeners (`lsof -nP -iTCP -sTCP:LISTEN -F pn`, with loopback dial fallback) and batched process metadata (`ps -axo pid=,ppid=,comm=`, `ps -axo pid=,args=`, lazy batched `lsof` CWDs).
   - Process attribution checks symlink-resolved CWD, executable path, and path-like command-line arguments, guarding against broad system/home directories and choosing the most specific workspace/service match (`MatchDepth`).
   - `FindServicePIDs` matches processes by executable, command-line args, and exact CWD so services sharing a directory or running without a port (e.g. queue workers) are identified accurately.
   - `StopWorkspace` skips foreign processes unless `--force` is passed.
3. **Single-Batch AppleScript Dispatcher (`internal/launcher/applescript.go`)**:
   - Compiles all selected tabs into one `osascript` invocation, prints stdout target directory only on non-dry-run launch so `turn()` can `cd` into it.
4. **Configuration Discovery (`resolveConfigDirs`)**:
   1. `--config-dir` flag
   2. `~/.config/turn/projects/` (canonical personal config dir)
   3. `$TURN_CONFIG_DIR`
   4. `./configs`
   5. `<binary_dir>/configs` and `<binary_dir>/../configs`

---

## YAML Schemas

### Workspace (`~/.config/turn/projects/<key>.yaml`)

```yaml
name: Example Stack
directory: ~/DevSpace/code/example

docker:
  - postgres17
  - redis

env:
  NODE_ENV: development

services:
  - id: api
    name: Backend API
    directory: backend          # Relative to workspace directory, or absolute
    command: PORT=20100 air
    port: 20100                 # Optional; auto-extracted from command if omitted
    env:
      PORT: 20100

  - id: worker
    name: Queue Worker
    directory: backend
    command: php artisan queue:work
```

### Global Settings (`~/.config/turn/settings.yaml`)

- `port_allocation.range` / `port_allocation.reserved`: Range and blacklist used by `turn next-port`.
- `restricted_ports`: Ports (int, `"min-max"`, or `{port, name}`) flagged as `⚠ RESTRICTED` in `turn check`, `turn ports`, and `turn on`.
- `auto_update`: `enabled` and `interval_hours`.

---

## Development & Maintenance

### Build & Test
```bash
make hooks        # Enable .githooks/ (pre-commit + pre-push)
make check        # Run lint (gofmt, go mod verify, go vet, bash -n) + test-race + build
```

### Release
```bash
make release VERSION=v1.0.1
```
Verifies clean synced `main`, passes `lint` + `test-race`, creates an annotated `v*` tag, and triggers `.github/workflows/release.yml` (which injects `updater.CurrentVersion` via `-ldflags`, verifies checksums and `--version`, and publishes macOS `arm64`/`amd64` assets).

### Codebase Memory (CBM)
- **Project name**: `Users-dhanu-DevSpace-activator`
- **Root path**: `/Users/dhanu/DevSpace/activator`
- Re-index after structural changes:
  ```javascript
  await tools["codebase-memory-mcp"].index_repository({
    repo_path: "/Users/dhanu/DevSpace/activator"
  });
  ```
