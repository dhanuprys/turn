#!/usr/bin/env bash
# Turn Universal Shell Bootstrap & Auto-Update
# https://github.com/dhanuprys/turn
#
# Add this line to your ~/.zshrc or ~/.bashrc:
#   source "$HOME/.turn/turn.sh"   (or your clone directory)

# Resolve repo root in both Zsh and Bash
if [ -n "$ZSH_VERSION" ]; then
    TURN_DIR="$(cd "$(dirname "${(%):-%x}")" && pwd)"
elif [ -n "$BASH_VERSION" ]; then
    TURN_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
else
    TURN_DIR="$(pwd)"
fi

export TURN_HOME="$TURN_DIR"

# 1. Bootstrap binary if missing
if [ ! -f "$TURN_DIR/bin/turn" ]; then
    mkdir -p "$TURN_DIR/bin"
    if command -v go >/dev/null 2>&1; then
        (cd "$TURN_DIR" && go build -o "$TURN_DIR/bin/turn" ./cmd/turn 2>/dev/null && ln -sf turn "$TURN_DIR/bin/activator")
    else
        ARCH="$(uname -m)"
        case "$ARCH" in
            arm64|aarch64) BIN_ARCH="darwin-arm64" ;;
            x86_64)        BIN_ARCH="darwin-amd64" ;;
            *)             BIN_ARCH="" ;;
        esac

        if [ -n "$BIN_ARCH" ]; then
            RELEASE_URL="https://github.com/dhanuprys/turn/releases/latest/download/turn-${BIN_ARCH}"
            curl -fsSL "$RELEASE_URL" -o "$TURN_DIR/bin/turn" 2>/dev/null && chmod +x "$TURN_DIR/bin/turn"
            ln -sf turn "$TURN_DIR/bin/activator" 2>/dev/null || true
        fi
    fi
fi

# 2. Non-blocking daily background update check (every 24 hours)
if [ -d "$TURN_DIR/.git" ] && command -v git >/dev/null 2>&1; then
    CHECK_FILE="$TURN_DIR/.last_update_check"
    NOW=$(date +%s)
    LAST_CHECK=0
    [ -f "$CHECK_FILE" ] && LAST_CHECK=$(cat "$CHECK_FILE" 2>/dev/null || echo 0)

    # 86400 seconds = 24 hours
    if [ $((NOW - LAST_CHECK)) -ge 86400 ]; then
        echo "$NOW" > "$CHECK_FILE"
        (
            cd "$TURN_DIR" && \
            git fetch --quiet origin main 2>/dev/null && \
            LOCAL=$(git rev-parse HEAD 2>/dev/null) && \
            REMOTE=$(git rev-parse origin/main 2>/dev/null) && \
            if [ "$LOCAL" != "$REMOTE" ] && [ -n "$REMOTE" ]; then
                touch "$TURN_DIR/.update_available"
            else
                rm -f "$TURN_DIR/.update_available"
            fi
        ) >/dev/null 2>&1 &
    fi

    if [ -f "$TURN_DIR/.update_available" ]; then
        printf "\033[1;33m💡 A new version of Turn is available!\033[0m Run \033[0;36mturn update\033[0m to upgrade.\n" >&2
    fi
fi

# 3. Initialize shell integration (functions and completions)
if [ -x "$TURN_DIR/bin/turn" ]; then
    eval "$("$TURN_DIR/bin/turn" init 2>/dev/null)"
fi
