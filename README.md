<p align="center">
  <img src="https://raw.githubusercontent.com/dhanuprys/turn/main/assets/banner.webp" alt="Turn Banner" width="100%" />
</p>

# ⚡ Turn

**Turn** is a macOS terminal workspace launcher, multi-service orchestrator, and port manager built with Go.

It replaces manual tab setup and port hunting with declarative YAML configs and one-word commands:

```bash
turn on my-app       # Launch services in Terminal tabs & cd to project root
turn check my-app    # Audit service status, foreign conflicts & collisions
turn off my-app      # Gracefully stop workspace services
turn ports           # Inspect all workspace ports and active listeners
```

---

## ✨ Features

- **🚀 Single-Batch Terminal Launch**: Opens all (or selected) services in tabbed macOS Terminal windows in one AppleScript batch.
- **🎯 Selective Service Control**: Run, check, or stop individual services by `id`, name, directory, or port (`turn on my-app api web`), or skip already-running tabs with `--skip-active`.
- **🛡️ Accurate Port & Process Attribution**: Uses a point-in-time `lsof` + `ps` snapshot to distinguish your own running services (`● RUNNING`), foreign processes (`✖ CONFLICT`), cross-workspace collisions (`⚠ COLLISION`), and reserved/infrastructure ports (`⚠ RESTRICTED`).
- **🛑 Safe Teardown (`turn off`)**: Stops only processes owned by the workspace (`SIGTERM` → `SIGKILL`), skipping foreign processes unless `--force` is passed.
- **🧭 Safe Port Allocator (`turn next-port`)**: Finds conflict-free ports in `20000–29999` across active sockets, workspace configs, and reserved ranges.
- **🤖 AI Agent Context (`turn snippet`)**: Writes accurate service/port documentation blocks into `AGENTS.md` or `CLAUDE.md`.
- **📂 Isolated User Configs**: Personal YAML profiles live in `~/.config/turn/projects/`, decoupled from the repository.
- **🔄 Background Auto-Updates**: Non-blocking daily update checks with one-command upgrades via `turn update`.

---

## 📦 Installation

### 1. Clone Turn

```bash
git clone https://github.com/dhanuprys/turn.git ~/.turn
```

### 2. Add to Shell Profile

Add to `~/.zshrc` (or `~/.bashrc`):

```bash
echo 'source "$HOME/.turn/turn.sh"' >> ~/.zshrc
source ~/.zshrc
```

> If `go` is installed, `turn.sh` compiles `bin/turn` automatically; otherwise it downloads the latest macOS release binary (`arm64` or `amd64`).

---

## 🎯 Commands

| Command | Description |
|---|---|
| `turn on <ws> [service...]` | Boot all or selected services in Terminal tabs and `cd` to workspace root (`turn <ws>` is shorthand) |
| `turn off <ws> [service...]` | Stop workspace services (`--force` to also kill foreign processes on declared ports) |
| `turn check <ws> [service...]` | Audit port availability, running services, collisions, and restricted ports |
| `turn ports` | Display global port map (`--conflicts` / `-c` to show only collisions, duplicates, or restricted ports) |
| `turn list` | List registered workspaces (`--raw` for keys, `--services <ws>` for service IDs, `--validate` to check directory existence) |
| `turn show <ws>` | Inspect workspace YAML (`--raw`, `--path`, `--json`) |
| `turn next-port` | Allocate free ports from `20000–29999` (`-n`, `-c` consecutive, `-s` start, `-r` range, `--json`, `-q`) |
| `turn snippet <ws>` | Generate AI agent Markdown block (`-w` write `AGENTS.md`, `-f <file>`, `-c` clipboard) |
| `turn example [name]` | List, inspect, or copy starter templates (`--copy`, `--as <name>`, `--force`) |
| `turn config` | Open `~/.config/turn` in your editor (`$EDITOR`, `agy-ide`, `code`, or `open`) |
| `turn update` | Update Turn (`--check` / `-c`, `--force` / `-f`) |
| `turn init` | Emit shell integration & Zsh/Bash completions |
| `turn uninstall` | Remove shell integration and binaries (`--purge`, `--yes`, `--dry-run`) |

### Common Launch Flags (`turn on` / `turn <ws>`)
- `-w`, `--new-window` — Open tabs in a dedicated new Terminal window
- `-s`, `--service <sel>` — Target specific service(s) by ID, name, directory, or port (repeatable or comma-separated)
- `--skip-active` — Skip launching services already running for this workspace
- `--dry-run` — Preview generated AppleScript and shell commands without launching
- `--config-dir <dir>` — Override workspace config directory

---

## ⚙️ Configuration

Workspace configs are YAML files stored in `~/.config/turn/projects/`:

```bash
# Copy a starter template
turn example fullstack --copy --as my-app

# Open ~/.config/turn in your editor
turn config
```

Example `~/.config/turn/projects/my-app.yaml`:

```yaml
name: My Awesome App
directory: ~/Projects/my-app

docker:
  - postgres17
  - redis

env:
  NODE_ENV: development

services:
  - id: api
    name: Backend API
    directory: backend             # Relative to workspace directory, or absolute
    command: air
    port: 8080                     # Optional: auto-extracted from command if omitted

  - id: web
    name: Frontend UI
    directory: frontend
    command: npm run dev -- --port 3000
    port: 3000

  - id: worker
    name: Queue Worker
    directory: backend
    command: php artisan queue:work
```

Subdirectories create hierarchical keys: `~/.config/turn/projects/work/api.yaml` → `turn on work/api`.

### Selective Service Control

When a `service` defines an `id` (or by name, directory, or port), you can target individual services:

```bash
turn on my-app api web
turn on my-app -s api --skip-active
turn check my-app api
turn off my-app web
```

---

## 🛠️ Global Settings (`~/.config/turn/settings.yaml`)

`turn config` creates a starter `settings.yaml` automatically if missing:

```yaml
port_allocation:
  range: "20000-29999"
  reserved:
    - 27017    # MongoDB
    - 5000     # macOS AirPlay
    - 7000     # macOS Control Center

restricted_ports:
  - port: 5432
    name: PostgreSQL
  - port: 6379
    name: Redis
  - "30000-30100"

auto_update:
  enabled: true
  interval_hours: 24
```

- `port_allocation.reserved`: Ports excluded by `turn next-port`.
- `restricted_ports`: Ports flagged with `⚠ RESTRICTED` in `turn check`, `turn ports`, and `turn on` pre-flight warnings (accepts single ports, `"min-max"` ranges, or `{port, name}` entries).

---

## 🧭 Port Allocation & AI Snippets

```bash
# Allocate free ports
turn next-port                    # Next clean port
turn next-port -c -n 2            # 2 consecutive ports (e.g. API + UI)
turn next-port -r 21000-22000     # Custom range
echo "API_PORT=$(turn next-port -q)" >> .env

# Sync service/port docs into AGENTS.md
turn snippet my-app -w
```

`turn snippet` wraps content between `<!-- turn:start -->` and `<!-- turn:end -->` so re-running `-w` updates only the Turn section without touching your custom instructions.

---

## 🗑️ Uninstallation

```bash
turn uninstall --dry-run   # Preview changes
turn uninstall             # Remove shell hooks & binaries (keeps ~/.config/turn)
turn uninstall --purge     # Remove everything including configs
```

---

## 🤝 Contributing

```bash
go test -v ./...
go build -o bin/turn ./cmd/turn
```

## 📄 License

MIT License. See [LICENSE](LICENSE) for details.
