<p align="center">
  <img src="https://raw.githubusercontent.com/dhanuprys/turn/main/assets/banner.webp" alt="Turn Banner" width="100%" />
</p>

# ⚡ Turn

**Turn** is a high-performance macOS terminal workspace launcher, development stack orchestrator, and port conflict manager built with Go.

It replaces messy shell scripts, manual tab opening, and port hunting with simple, declarative YAML configuration files and instant commands:

```bash
turn on my-app      # Boots all services in Terminal tabs & jumps to your project
turn off my-app     # Gracefully stops all processes on that workspace's ports
turn ports          # Audits network ports across all projects concurrently in <15ms
```

---

## ✨ Features

- **🚀 Instant Tab Batching**: Launches all workspace services in a single AppleScript batch (~1s total) without window focus bouncing or keyboard hijacking.
- **⚡ Blazing Fast Port Auditor**: Uses Go goroutines (`net.DialTimeout`) to probe all project ports concurrently in under 15 milliseconds.
- **🛡️ Pre-Flight Conflict Detection**: Warns you immediately before booting if any required port is already held by another process or workspace.
- **🛑 Clean Teardown (`turn off`)**: Gracefully shuts down active services (`SIGTERM` with clean `SIGKILL` fallback).
- **📂 Isolated User Configurations**: Personal project configs live in `~/.config/turn/projects/`, completely decoupled from git so upstream updates never cause merge conflicts.
- **🔄 Built-in Auto-Updates**: Non-blocking daily background update checks and one-command upgrades via `turn update`.
- **🖥️ Dual Shell Support**: First-class Zsh and Bash support with interactive tab completions and current shell directory switching.

---

## 📦 Quick Installation

### 1. Clone Turn
Clone Turn into `~/.turn` (or any directory of your choice):

```bash
git clone https://github.com/dhanuprys/turn.git ~/.turn
```

### 2. Add to Shell Profile
Add the universal bootstrap line to your `~/.zshrc` (or `~/.bashrc`):

```bash
echo 'source "$HOME/.turn/turn.sh"' >> ~/.zshrc
```

*(For Bash users, append to `~/.bashrc` instead)*

### 3. Reload Shell
```bash
source ~/.zshrc
```

> **Note**: If you have `go` installed, Turn compiles automatically. If not, Turn downloads the precompiled binary directly for your macOS architecture (`arm64` Apple Silicon or `amd64` Intel).

---

## 🎯 Usage Cheat Sheet

| Command | Description |
|---|---|
| `turn on <workspace>` | Boots services in Terminal tabs and redirects shell to the project directory |
| `turn on -w <workspace>` | Boots services into a **dedicated new Terminal window** |
| `turn on --dry-run <workspace>` | Previews generated AppleScript and commands without launching |
| `turn <workspace>` | Shorthand for `turn on <workspace>` |
| `turn off <workspace>` | Gracefully stops all running services listening on workspace ports |
| `turn ports` (or `turn status`) | Displays global port allocation map, active listeners, and detects collisions |
| `turn check <workspace>` | Checks port availability and identifies conflicts for a specific workspace |
| `turn show <workspace>` (or `inspect`) | Inspects YAML configuration, file path (`--path`), or raw output (`--raw`) |
| `turn list` | Lists all available workspaces |
| `turn example` (or `examples`) | Shows available workspace templates; inspect with `turn example <name>` or copy with `--copy` |
| `turn next-port` | Finds & prints the next clean, conflict-free port (safe range: `20000-29999`) |
| `turn snippet <workspace>` | Generates Markdown documentation snippet for AI agents (`AGENTS.md`). Supports `-w`, `-c`, `-f` |
| `turn config` | Opens your `~/.config/turn` directory in your configured editor (`$EDITOR`, `code`, etc.) |
| `turn update` | Updates Turn to the latest version. Supports `--check` (`-c`) and `--force` (`-f`) |
| `turn uninstall` | Uninstalls Turn, cleans shell profiles, and removes binaries. Supports `--purge`, `--yes`, `--dry-run` |

---

## ⚙️ Configuration Guide

Workspace configurations are declarative YAML files stored in `~/.config/turn/projects/`.

### Creating Your First Workspace

You can copy a pre-built template with one command, or create a configuration manually:

```bash
# 1. View built-in templates
turn examples

# 2. Copy a template directly into your projects folder
turn example fullstack --copy --as my-app

# 3. Edit your new configuration in your editor
turn config
```

Or create a file directly in `~/.config/turn/projects/my-app.yaml`:

```bash
mkdir -p ~/.config/turn/projects
cat << 'EOF' > ~/.config/turn/projects/my-app.yaml
# Descriptive name shown in banners
name: My Awesome App

# Base project directory (~ and environment variables are expanded)
directory: ~/Projects/my-app

# Optional: Docker container dependencies
docker:
  - postgres17
  - redis

# Optional: Environment variables shared across all services
env:
  NODE_ENV: development

# Services to spawn in dedicated Terminal tabs
services:
  - name: Backend API
    directory: backend             # Relative to workspace directory, or absolute
    command: air
    port: 8080                    # Explicit port (auto-extracted from command if omitted)

  - name: Frontend UI
    directory: frontend
    command: npm run dev -- --port 3000
    port: 3000
EOF
```

Now you can immediately launch it:

```bash
turn on my-app
```

### Hierarchical Workspaces (Subdirectories)
You can organize workspaces into subdirectories inside `projects/`:
```text
~/.config/turn/
├── settings.yaml          # Global settings
└── projects/              # Dedicated workspace directory
    ├── personal/
    │   └── blog.yaml      # -> turn on personal/blog
    └── work/
        ├── api.yaml       # -> turn on work/api
        └── all.yaml       # -> turn on work/all
```

### Inspecting Workspace Configurations (`turn show`)

You can inspect any workspace configuration without opening an editor:

```bash
# View interactive styled configuration card with line numbers and metadata
turn show momenu

# Output pure raw YAML directly (ideal for piping or redirecting)
turn show momenu --raw > momenu.yaml
turn show momenu | grep port

# Get only the absolute file path
turn show momenu --path
# -> /Users/dhanu/.config/turn/projects/momenu.yaml

# Output parsed workspace model as JSON
turn show momenu --json
```

---

## 🧭 Safe Port Allocation (`turn next-port`)

Turn includes a smart port allocator designed to eliminate manual port hunting and address-in-use collisions when setting up `.env` files for new services.

### Why the `20000 – 29999` Band?
- **Avoids system collisions**: Well clear of macOS AirPlay (`:5000`), Control Center (`:7000`), and shared dev databases (`:3306`, `:5432`, `:6379`, `:8123`, `:9000`).
- **Avoids OS ephemeral ports**: Comfortably below the dynamic outbound port ranges on macOS (`49152+`) and Linux (`32768+`), preventing intermittent socket conflicts.
- **Unprivileged**: Requires no `sudo` / root permissions.
- **Easy to remember**: Clean, predictable 5-digit port numbers.

### CLI Usage & Piping

```bash
# 1. Get the next clean, unallocated port
$ turn next-port
20242

# 2. Pipe directly into your project's .env
$ echo "API_PORT=$(turn next-port)" >> .env

# 3. Allocate multiple free ports
$ turn next-port -n 3
20242
20243
20244

# 4. Require consecutive ports (ideal for frontend + backend stacks)
$ turn next-port -c -n 2
20250
20251

# 5. Search starting from a specific port or within a custom range
$ turn next-port -s 20300
$ turn next-port -r 21000-25000
```

### Customizing Defaults (`~/.config/turn/settings.yaml`)

You can customize the allocation range and reserved blacklist by creating a `settings.yaml` in `~/.config/turn/`:

```yaml
# ~/.config/turn/settings.yaml
port_allocation:
  range: "20000-29999"
  reserved:
    - 27017    # MongoDB
    - 5000     # macOS AirPlay
    - 7000     # macOS Control Center

auto_update:
  enabled: true        # Enable background update checks (default: true)
  interval_hours: 24   # Check frequency in hours (default: 24)
```

---

## 🤖 AI Agent Integration (`turn snippet`)

When collaborating with AI coding agents (OpenCode, Claude Code, Cursor, Copilot), the agent needs to know how your dev stack is structured, which ports are reserved, and how to allocate new ports without collisions.

Turn provides an automated generator:

```bash
# Print snippet to stdout
turn snippet my-app

# Write or update directly into ./AGENTS.md
turn snippet my-app -w

# Copy directly to your macOS clipboard
turn snippet my-app -c

# Write to a custom file (e.g. CLAUDE.md)
turn snippet my-app -f CLAUDE.md
```

### Key Features:
- **Zero Hallucination**: Generates an exact table of services, working directories, startup commands, and ports directly from your Turn YAML configuration.
- **Smart Replacement**: Uses semantic tags (`<!-- turn:start -->` ... `<!-- turn:end -->`) so running `turn snippet <workspace> -w` in the future cleanly replaces the block without overwriting your custom instructions.
- **Agent Rules**: Embeds explicit instructions telling the AI never to change `.env` ports without checking `turn ports` and to use `turn next-port` when creating new services.

---

## 🔄 How Auto-Updating Works

1. **Daily Non-Blocking Background Check**: When opening a terminal session (`eval "$(turn init)"` or `source turn.sh`), Turn checks once every 24 hours in a detached background process (`turn update --background`). It **never adds startup latency** to your shell.
2. **Notification**: If an update is detected, Turn displays a gentle tip on your next shell launch:
   ```text
   💡 A new version of Turn is available! Run turn update to upgrade.
   ```
3. **Checking Upstream**:
   ```bash
   turn update --check   # Or turn update -c
   ```
4. **Upgrading**:
   ```bash
   turn update           # Fast-forwards git and recompiles, or downloads release binary
   turn update --force   # Force rebuild / reinstall
   ```

---

## 🗑️ Uninstallation

If you ever wish to remove Turn from your machine, Turn provides a dedicated uninstaller command that cleans up shell integrations and binaries cleanly:

```bash
turn uninstall
```

### Options

| Flag | Description |
|---|---|
| `--purge`, `-p` | Also deletes your workspace configurations and `settings.yaml` in `~/.config/turn` |
| `--yes`, `-y` | Skips confirmation prompts (useful for scripts) |
| `--dry-run` | Previews files and shell profile lines that would be modified or deleted without making changes |

### Previewing Removal (Dry Run)
You can see exactly what would be removed prior to deleting anything:

```bash
turn uninstall --dry-run
```

### Complete Removal (Purge)
To delete Turn along with all your workspace YAML configs:

```bash
turn uninstall --purge
```

### What `turn uninstall` Does:
1. **Shell Profile Cleanup**: Automatically finds and removes `turn init` / `turn.sh` integration lines from `~/.zshrc`, `~/.bashrc`, `~/.zprofile`, `~/.bash_profile`, and `~/.profile` while leaving your other aliases and settings intact.
2. **State Cleanup**: Deletes `.last_update_check` and `.update_available` runtime notification files.
3. **Workspace Configurations**: Retains `~/.config/turn` by default (or deletes it if `--purge` is specified or confirmed interactively).
4. **Binary & Directory Removal**: Removes `~/.turn` (if standard installation directory), the active binary `bin/turn`, and the companion `bin/activator` symlink.

---

## 🤝 Contributing

Contributions, issues, and feature requests are welcome!

```bash
# Run tests
go test -v ./...

# Build binary
go build -o bin/turn ./cmd/turn
```

---

## 📄 License

MIT License. See [LICENSE](LICENSE) for details.
