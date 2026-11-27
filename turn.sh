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

# 2. Initialize shell integration, completions, and background update checks
if [ -x "$TURN_DIR/bin/turn" ]; then
    eval "$("$TURN_DIR/bin/turn" init 2>/dev/null)"
fi
