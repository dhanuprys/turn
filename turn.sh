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
            CHECKSUM_URL="https://github.com/dhanuprys/turn/releases/latest/download/checksums.txt"
            TMP_BIN="$TURN_DIR/bin/.turn-dl-$$"
            TMP_CHK="$TURN_DIR/bin/.chk-dl-$$"

            if curl -fsSL "$RELEASE_URL" -o "$TMP_BIN" 2>/dev/null; then
                # Attempt checksum verification if checksums.txt is published
                if curl -fsSL "$CHECKSUM_URL" -o "$TMP_CHK" 2>/dev/null; then
                    EXPECTED_HASH=$(grep "turn-${BIN_ARCH}" "$TMP_CHK" | awk '{print $1}')
                    if [ -n "$EXPECTED_HASH" ] && command -v shasum >/dev/null 2>&1; then
                        ACTUAL_HASH=$(shasum -a 256 "$TMP_BIN" | awk '{print $1}')
                        if [ "$EXPECTED_HASH" != "$ACTUAL_HASH" ]; then
                            rm -f "$TMP_BIN" "$TMP_CHK"
                            exit 1
                        fi
                    fi
                    rm -f "$TMP_CHK"
                fi
                chmod +x "$TMP_BIN"
                mv -f "$TMP_BIN" "$TURN_DIR/bin/turn"
                ln -sf turn "$TURN_DIR/bin/activator" 2>/dev/null || true
            else
                rm -f "$TMP_BIN"
            fi
        fi
    fi
fi

# 2. Initialize shell integration, completions, and background update checks
if [ -x "$TURN_DIR/bin/turn" ]; then
    eval "$("$TURN_DIR/bin/turn" init 2>/dev/null)"
fi
