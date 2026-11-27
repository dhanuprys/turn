# Turn (`activator`) — macOS Terminal Workspace Engine

`turn` is a high-performance Go-based workspace launcher, development environment orchestrator, and port manager tailored for macOS. It parses declarative YAML configuration files, audits network ports concurrently using goroutines, opens multi-service stacks across tabbed macOS Terminal sessions in a single batch, gracefully stops active services, and seamlessly redirects the caller's interactive shell to the project root.

The repository is published at **https://github.com/dhanuprys/turn**.

---

## Architecture & Project Structure

```text
/Users/dhanu/DevSpace/activator/
├── .github/
│   └── workflows/
│       ├── test.yml           # CI: go test on macOS + Linux for every push/PR
│       └── release.yml        # CD: builds darwin/arm64 + darwin/amd64 on v* tags
├── bin/
│   ├── turn                   # Compiled Go binary (git-ignored)
│   └── activator              # Symlink to turn (backward compatibility, git-ignored)
├── cmd/
│   └── turn/
│       └── main.go            # CLI entrypoint built with urfave/cli/v2
├── internal/
│   ├── config/                # YAML configuration loader & validation
│   │   ├── types.go           # Workspace and Service models
│   │   ├── loader.go          # Multi-directory discovery and path expansion
│   │   ├── loader_test.go
│   │   ├── settings.go        # Global settings loader & port range parser
│   │   └── settings_test.go
│   ├── launcher/              # AppleScript batch runner for macOS Terminal.app
│   │   ├── applescript.go     # Single-batch osascript generator & executor
│   │   └── applescript_test.go
│   ├── port/                  # Network port scanner & conflict detection
│   │   ├── scanner.go         # Concurrent goroutine TCP prober & PID resolver
│   │   ├── scanner_test.go
│   │   ├── allocator.go       # Safe port allocator & consecutive range finder
│   │   └── allocator_test.go
│   ├── updater/               # Auto-update engine & GitHub release manager
│   │   ├── updater.go         # Git pull / binary downloader / background checker
│   │   └── updater_test.go
│   ├── uninstaller/           # Clean uninstallation & shell cleanup
│   │   ├── uninstaller.go     # Shell rc scanner/cleaner & file purger
│   │   └── uninstaller_test.go
│   └── ui/                    # ANSI colored tables and console formatting
│       ├── colors.go
│       ├── box.go             # Modern rounded card component & string layout
│       ├── box_test.go
│       ├── table.go
│       ├── table_test.go
│       ├── show.go            # Workspace config inspector & YAML formatter
│       ├── show_test.go
│       ├── example.go         # Starter templates viewer & table
│       ├── example_test.go
│       ├── snippet.go         # AI agent Markdown snippet & AGENTS.md updater
│       └── snippet_test.go
├── configs/
│   └── examples/              # Public, committed templates for new users
│       ├── fullstack.yaml
│       └── microservices.yaml
├── turn.sh                    # Universal shell bootstrap & auto-update hook
├── .gitignore
├── go.mod                     # Go module (urfave/cli/v2, gopkg.in/yaml.v3)
├── go.sum
├── README.md                  # Public quickstart & documentation
└── AGENTS.md                  # System documentation & agent guide
```

> **Important**: Personal workspace configs are **never committed**. They live in
> `~/.config/turn/projects/` (outside the repo) and are additionally git-ignored inside
> `configs/` so an accidental copy cannot leak into the public repository.

---

## Command Reference

The primary command syntax is `turn on <workspace>`:

| Command | Description |
|---|---|
| `turn on <workspace>` | Boots workspace services in Terminal tabs and redirects shell to project directory. |
| `turn on -w <workspace>` | Boots workspace tabs into a dedicated new Terminal window. |
| `turn on --dry-run <workspace>` | Previews generated AppleScript and commands without launching. |
| `turn off <workspace>` | Gracefully stops all active services listening on that workspace's ports (`SIGTERM` $\rightarrow$ `SIGKILL`). |
| `turn ports` or `turn status` (`-p`) | Displays global port allocation map, active listeners, and detects cross-workspace collisions. |
| `turn check <workspace>` (`-c`) | Checks port availability and identifies conflicts specifically for that workspace. |
| `turn show <workspace>` (or `inspect`) | Inspects YAML configuration with line numbers & metadata, or outputs raw YAML (`--raw`), file path (`--path`), or JSON (`--json`). |
| `turn next-port` | Finds and allocates clean, conflict-free ports from the safe range (`20000-29999`). Supports `-n`, `-c`, `-s`, `-r`, `--json`. |
| `turn snippet <workspace>` | Generates Markdown documentation snippet for AI agents (`AGENTS.md`). Supports `-w`, `-c`, `-f`. |
| `turn list` (`-l`) | Lists all registered workspaces. Pass `--raw` for one-per-line keys. |
| `turn example` (or `examples`) | Shows available workspace templates; inspect with `turn example <name>` or copy with `--copy`. |
| `turn config` | Opens `~/.config/turn` in the user's editor (`$EDITOR`, `agy-ide`, `code`, or `open`). |
| `turn update` | Updates Turn to the latest version. Supports `--check` (`-c`) and `--force` (`-f`). |
| `turn uninstall` | Uninstalls Turn, cleans shell profiles, and removes binaries. Supports `--purge`, `--yes`, `--dry-run`. |
| `turn init` | Emits shell integration for Zsh **and** Bash with non-blocking background checks. |
| `turn -v` / `--version` | Prints the CLI version. |
| `turn <workspace>` | Shorthand defaulting to `turn on <workspace>`. |
| `boot <workspace>` | Backward-compatible alias for `turn on <workspace>`. |

---

## Core Engine & Performance Highlights

1. **Native Go Binary with `urfave/cli/v2`**:
   - Zero interpreter startup latency (~1-3 ms execution time).
   - Self-contained binary compiled to `bin/turn`.
2. **Intuitive Command Interface**:
   - `turn on <workspace>` boots the services.
   - `turn off <workspace>` tears down the services.
   - Running `turn <workspace>` without a subcommand defaults directly to `turn on <workspace>`.
3. **Concurrent Goroutine Port Probing**:
   - Instead of slow sequential shell calls to `lsof`, port scanning runs concurrent TCP probes using `net.DialTimeout` (30ms).
   - Global port audits (`turn ports`) inspect all project ports in **under 15 milliseconds**.
   - Automatically resolves listening PIDs and command names (`ps -p <pid> -o comm=`).
4. **Single-Batch AppleScript Tab Dispatcher**:
   - Compiles and batches all workspace tabs into a **single AppleScript invocation** (`osascript`) rather than launching tabs in individual loops with separate sleep intervals.
   - Eliminates window focus fighting across macOS applications.
   - Safely creates a window if zero Terminal windows are currently open (`if (count of windows) is 0 then do script ""`).
5. **Dedicated New Window Support (`-w` / `--new-window`)**:
   - By default, tabs are appended to the frontmost Terminal window.
   - Passing `-w` or `--new-window` spins up a dedicated new Terminal window for the workspace.
6. **Pre-Flight Port Audit & Conflict Warnings**:
   - Warns immediately before launching if any required port is already bound by an active process, preventing confusing runtime crashes.
7. **Clean Stdout / Stderr Separation**:
   - All interactive UI output, ANSI banners, and status messages print to `os.Stderr`.
   - On successful boot, only the workspace's target directory path is written to `os.Stdout`, allowing shell wrappers to cleanly execute `cd "$target_dir"`.

---

## Configuration Discovery Order

`internal/config.FindConfigs` and `FindWorkspace` accept **multiple directories** and
merge them, with earlier directories winning on duplicate workspace keys.

Resolution order (`resolveConfigDirs` in `cmd/turn/main.go`):

1. `--config-dir` flag (highest priority, single directory).
2. `~/.config/turn/projects/` — **canonical location for personal configs**.
3. `$TURN_CONFIG_DIR` (legacy alias: `$ACTIVATOR_CONFIG_DIR`).
4. `./configs` (current working directory).
5. `<binary_dir>/configs` and `<binary_dir>/../configs` (bundled examples).

If none exist, `~/.config/turn/projects` is used as a fallback (and created by `turn config`).

---

## Declarative YAML Configuration Schema

```yaml
# Descriptive name displayed during boot sequence
name: STEMSIFAST AIO

# Project root directory (~ and environment variables are expanded automatically)
directory: ~/DevSpace/code/stemsifast

# Optional: Shared Docker container dependencies from ~/DevSpace/docker/
docker:
  - postgres17
  - redis
  - mongodb

# Optional: Workspace-wide environment variables applied to all services
env:
  NODE_ENV: development

# List of services to launch in dedicated Terminal tabs
services:
  - name: User Directory Service
    directory: sup/user-directory-service      # Relative to workspace directory, or absolute
    command: API_PORT=30301 bun run serve
    port: 30301                               # Explicit integer port (auto-extracted if omitted)
    env:                                      # Optional per-service env overrides
      API_PORT: 30301

  - name: Central Log Service
    directory: sup/central-log-service
    command: PORT=30302 air
    port: 30302
```

Subdirectories create hierarchical keys: `~/.config/turn/projects/stemsifast/all.yaml` $\rightarrow$ `turn on stemsifast/all`.

---

## Shell Integration

### Recommended (universal bootstrap)

Add to `~/.zshrc` **or** `~/.bashrc`:

```bash
source "$HOME/.turn/turn.sh"
```

`turn.sh` performs three jobs:

1. **Resolve repo root** in both Zsh (`${(%):-%x}`) and Bash (`${BASH_SOURCE[0]}`), exporting `TURN_HOME`.
2. **Bootstrap the binary** if `bin/turn` is missing: compile with `go build` when Go is available, otherwise download the matching release asset (`turn-darwin-arm64` / `turn-darwin-amd64`) from GitHub.
3. **Non-blocking auto-update check** (max once per 24h, tracked via `~/.config/turn/.last_update_check`): runs `turn update --background` in a detached background subshell, touches `.update_available` when behind, and prints a one-line upgrade hint. Never blocks shell startup.

### Manual / direct (binary path init)

```zsh
eval "$($HOME/DevSpace/activator/bin/turn init 2>/dev/null)" || true
```

`turn init` emits:

1. `bin/` prepended to `$PATH` (enabling `turn` globally).
2. Non-blocking daily background update check & notification hook (`turn update --background`).
3. The `turn()` shell function: runs `turn on <workspace>`, captures stdout, and `cd`s into the returned directory; passes through `off`, `ports`, `check`, `list`, `next-port`, `config`, `update`, `init`, `-v`.
4. Backward-compatibility aliases: `boot` $\rightarrow$ `turn on`, `boot-config` $\rightarrow$ `turn config`.
5. Zsh completion (`compdef _turn_completion`) **and** Bash completion (`complete -F _turn_bash_completion`), both listing subcommands plus live workspace keys from `turn list --raw`.

---

## Personal Workspaces Catalog (local only — not committed)

These live in `~/.config/turn/projects/` and are git-ignored if copied into `configs/`:

| Key | Workspace Name | Workspace Directory | Ports & Services |
|---|---|---|---|
| `aquafish` | Aquafish | `~/DevSpace/code/submission/aquafish` | Frontend (`:20270`), Backend (`:20271`), Data Engine (`:20272`), Reverb (`:20273`), Processor, Worker |
| `cne` | Project Niang (CNE) | `~/DevSpace/code/project-niang` | Backend (`:20250`), Frontend (`:20251`) |
| `exstem` | Exstem Dev Environment | `~/DevSpace/code/stemsi/exstem` | Exstem API (`:20221`), Exstem UI (`:20220`) |
| `fraction` | Fraction Learning Module | `~/DevSpace/code/llm-fraction-learning-module` | Fraction API (`:20291`), Fraction UI (`:20290`) |
| `itekes` | Itekes Journal | `~/DevSpace/code/gmahendra/itekes-journal` | Itekes Backend (`:20240`), Itekes Frontend (`:20241`) |
| `lapakita` | Lapak Kita 55 Dev Environment | `~/DevSpace/code/lapakkita55/ads-lapakkita55` | Lapak Kita 55 API (`:20241`), Lapak Kita 55 UI (`:20240`) |
| `momenu` | Momenu Dev Environment | `~/DevSpace/code/momenu` | Momenu API (`:20261`), Momenu UI (`:20260`) |
| `tokostemsi` | Toko Stemsi Dev Environment | `~/DevSpace/code/lapakkita55/tokostemsi` | Toko Stemsi API (`:20231`), Toko Stemsi UI (`:20230`) |
| `undiksha-ctf` | Undiksha CTF 2026 | `~/DevSpace/code/submission/ctf-undiksha` | CTF Laravel (`:20280`), CTF Frontend Dev (`:20281`) |
| `stemsifast/all` | STEMSIFAST AIO | `~/DevSpace/code/stemsifast` | User Directory (`:30301`), Central Log (`:30302`), Auth Backend (`:30310`), Auth UI (`:30311`), Karya Backend (`:30330`), Karya UI (`:30331`), SASCA Backend (`:30340`), SASCA UI (`:30341`) |

Committed public examples: `configs/examples/fullstack.yaml`, `configs/examples/microservices.yaml`.

---

## Repository Hygiene & `.gitignore` Policy

Tracked: Go source, tests, `configs/examples/**`, `turn.sh`, workflows, docs, `go.mod`/`go.sum`.

Ignored:

- `bin/`, `/turn`, `/activator`, `dist/`, `*.exe`, `*.test`, `*.out` (build artifacts)
- `configs/*.yaml`, `configs/**/*.yaml` (and `.yml`) **with `!configs/examples/` re-included** (personal configs)
- `.last_update_check`, `.update_available`, `.cache/` (runtime state)
- `.DS_Store`, `._*`, `.Trashes`, `Thumbs.db` (macOS/Windows noise)
- `.idea/`, `.vscode/`, `*.swp`, `*~`, `.agy/` (editor state)
- `coverage.txt`, `coverage.out` (test artifacts)

> Note: `/turn` and `/activator` are anchored to the repo root on purpose — an
> unanchored `turn` pattern would also ignore `cmd/turn/`.

---

## Uninstallation Architecture (`internal/uninstaller`)

Turn provides an automated uninstallation subsystem:

1. **Candidate Shell Files**: Scans `~/.zshrc`, `~/.bashrc`, `~/.zprofile`, `~/.bash_profile`, and `~/.profile`.
2. **Safe Regex Parsing**: Strips Turn integration lines (`turn init`, `turn.sh`, etc.) without altering any custom aliases or user variables.
3. **State Files Cleanup**: Removes runtime notification cache files (`.last_update_check`, `.update_available`).
4. **Workspace Config Preservation vs. Purge**:
   - Default: Keeps `~/.config/turn` intact so user configs are safe if reinstalled later.
   - With `--purge` (`-p`): Deletes `~/.config/turn` entirely.
5. **Binary & Installation Removal**: Deletes `~/.turn` (if standard directory), the executable (`bin/turn`), and companion symlink (`bin/activator`).
6. **Dry Run**: Pass `--dry-run` to preview all shell line removals and file deletions without touching anything.

---

## AI Agent Context Generation (`turn snippet`)

Turn provides an automated documentation generator (`internal/ui/snippet.go`) to inform AI coding agents (OpenCode, Claude Code, Cursor, Copilot) of the project's services and port allocations:

1. **Commands**:
   - `turn snippet <workspace>`: Prints the markdown block to stdout.
   - `turn snippet <workspace> -w`: Appends or safely updates `./AGENTS.md`.
   - `turn snippet <workspace> -f <path>`: Writes or updates a custom documentation file (e.g. `CLAUDE.md`).
   - `turn snippet <workspace> -c`: Copies the snippet directly to the macOS clipboard via `pbcopy`.
2. **Deterministic Update Semantics**:
   - Wraps the generated block between `<!-- turn:start -->` and `<!-- turn:end -->`.
   - Re-running `turn snippet <workspace> -w` automatically replaces the existing Turn block in the target file without overwriting surrounding user instructions or prompts.
3. **Agent Directives Embedded**:
   - Pre-flight port verification instructions.
   - Prohibition against arbitrary port assignments.
   - Usage instructions for `turn next-port` to allocate clean ports from `20000-29999`.

---

## Development & Maintenance

### Building the Binary
```bash
go build -o bin/turn ./cmd/turn && ln -sf turn bin/activator
```

### Running Tests
```bash
go test -v ./...
```

### Formatting & Vetting
```bash
gofmt -l . && go vet ./...
```

### Publishing a Release
```bash
git tag v1.0.1 && git push origin v1.0.1
```
The `release.yml` workflow builds `turn-darwin-arm64` and `turn-darwin-amd64` and attaches them to the GitHub release.

### Adding a New Personal Workspace
1. Create a `.yaml` file under `~/.config/turn/projects/` (never inside the repo):
   ```bash
   cat << 'EOF' > ~/.config/turn/projects/myproject.yaml
   name: My Project
   directory: ~/DevSpace/code/myproject
   services:
     - name: Backend API
       directory: backend
       command: air
       port: 8080
     - name: Frontend Web
       directory: frontend
       command: npm run dev -- --port 3000
       port: 3000
   EOF
   ```
2. Verify with `turn check myproject` or `turn ports`.
3. Re-index codebase in Codebase Memory (`codebase-memory-mcp`).

---

## Codebase Memory (CBM)

- **Project name**: `Users-dhanu-DevSpace-activator`
- **Root path**: `/Users/dhanu/DevSpace/activator`
- Re-index after structural changes:
  ```javascript
  await tools["codebase-memory-mcp"].index_repository({
    repo_path: "/Users/dhanu/DevSpace/activator"
  });
  ```
