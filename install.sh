#!/bin/sh
# macflock installer.
#
#   curl -fsSL https://raw.githubusercontent.com/asrithtanniru/macflock/main/install.sh | sh
#
# Options go after `sh -s --`, e.g.  ... | sh -s -- --cli-only
#   --cli-only          just the `macflock` command, no menu bar app
#   --version vX.Y.Z    a specific release instead of the latest
#   --uninstall         remove the app, the command and the background services
#
# Nothing here needs sudo. The app goes to /Applications (or ~/Applications),
# the command to the first writable of /opt/homebrew/bin, /usr/local/bin,
# ~/.local/bin. Downloads are checked against the release's SHA256SUMS.
set -eu

REPO="asrithtanniru/macflock"
VERSION="${MACFLOCK_VERSION:-latest}"
MODE="install"

ok()   { printf '  \033[32m✓\033[0m %s\n' "$*"; }
say()  { printf '  %s\n' "$*"; }
warn() { printf '  \033[33m!\033[0m %s\n' "$*"; }
die()  { printf '  \033[31m✗\033[0m %s\n' "$*" >&2; exit 1; }

while [ $# -gt 0 ]; do
  case "$1" in
    --cli-only) MODE="cli" ;;
    --uninstall) MODE="uninstall" ;;
    --version) shift; [ $# -gt 0 ] || die "--version needs a value, e.g. v0.3.0"; VERSION="$1" ;;
    --version=*) VERSION="${1#*=}" ;;
    -h|--help) say "usage: install.sh [--cli-only] [--version vX.Y.Z] [--uninstall]"; exit 0 ;;
    *) die "unknown option: $1" ;;
  esac
  shift
done

[ "$(uname -s)" = "Darwin" ] || die "macflock runs on macOS."

ARCH="amd64"
if [ "$(sysctl -in hw.optional.arm64 2>/dev/null || echo 0)" = "1" ]; then ARCH="arm64"; fi

if [ -w /Applications ]; then APP_DIR="/Applications"; else APP_DIR="$HOME/Applications"; fi
APP="$APP_DIR/macflock.app"

BIN_DIR=""
for d in /opt/homebrew/bin /usr/local/bin; do
  if [ -d "$d" ] && [ -w "$d" ]; then BIN_DIR="$d"; break; fi
done
[ -n "$BIN_DIR" ] || BIN_DIR="$HOME/.local/bin"

UID_DOMAIN="gui/$(id -u)"
AGENTS="com.macflock.executor com.macflock.server"

quit_app() {
  osascript -e 'tell application id "dev.macflock.flockbar" to quit' >/dev/null 2>&1 || true
  pkill -f "macflock.app/Contents/MacOS/macflock" >/dev/null 2>&1 || true
}

# ---------- uninstall ----------
if [ "$MODE" = "uninstall" ]; then
  for label in $AGENTS; do
    plist="$HOME/Library/LaunchAgents/$label.plist"
    if [ -f "$plist" ]; then
      launchctl bootout "$UID_DOMAIN" "$plist" >/dev/null 2>&1 || true
      rm -f "$plist"
      ok "stopped $label"
    fi
  done
  quit_app
  for a in /Applications/macflock.app "$HOME/Applications/macflock.app"; do
    if [ -d "$a" ]; then rm -rf "$a"; ok "removed $a"; fi
  done
  for d in /opt/homebrew/bin /usr/local/bin "$HOME/.local/bin"; do
    if [ -e "$d/macflock" ] || [ -L "$d/macflock" ]; then
      if rm -f "$d/macflock"; then ok "removed $d/macflock"; else warn "couldn't remove $d/macflock"; fi
    fi
  done
  say ""
  say "Kept ~/.macflock (your settings, and the queue if this Mac hosted a pool)."
  say "Remove it too with:  rm -rf ~/.macflock"
  exit 0
fi

# ---------- install ----------
if [ "$VERSION" = "latest" ]; then
  BASE="https://github.com/$REPO/releases/latest/download"
else
  BASE="https://github.com/$REPO/releases/download/$VERSION"
fi

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT INT TERM

fetch() { curl -fsSL --retry 2 -o "$TMP/$1" "$BASE/$1" || die "couldn't download $1 from $BASE"; }

verify() {
  want="$(awk -v f="$1" '$2 == f || $2 == "*"f { print $1 }' "$TMP/SHA256SUMS")"
  [ -n "$want" ] || die "$1 isn't listed in SHA256SUMS"
  got="$(shasum -a 256 "$TMP/$1" | awk '{ print $1 }')"
  [ "$want" = "$got" ] || die "checksum mismatch for $1; not installing"
}

printf '\n  \033[38;5;208m●\033[0m installing macflock (%s)\n\n' "$VERSION"
fetch SHA256SUMS

mkdir -p "$BIN_DIR"
if [ "$MODE" = "cli" ] || [ "$ARCH" != "arm64" ]; then
  [ "$ARCH" = "arm64" ] || warn "this is an Intel Mac: installing the command only (the menu bar app needs Apple Silicon)"
  asset="macflock-darwin-$ARCH"
  fetch "$asset"
  verify "$asset"
  rm -f "$BIN_DIR/macflock"
  install -m 0755 "$TMP/$asset" "$BIN_DIR/macflock"
  ok "command  $BIN_DIR/macflock"
else
  asset="macflock-macos-arm64.zip"
  fetch "$asset"
  verify "$asset"
  mkdir -p "$TMP/x" "$APP_DIR"
  ditto -x -k "$TMP/$asset" "$TMP/x"
  [ -d "$TMP/x/macflock.app" ] || die "the download didn't contain macflock.app"
  quit_app
  rm -rf "$APP"
  mv "$TMP/x/macflock.app" "$APP"
  xattr -dr com.apple.quarantine "$APP" >/dev/null 2>&1 || true
  ok "app      $APP"
  rm -f "$BIN_DIR/macflock"
  ln -s "$APP/Contents/Resources/macflock" "$BIN_DIR/macflock"
  ok "command  $BIN_DIR/macflock"
fi

# Background services from an earlier install restart on the new binary.
for label in $AGENTS; do
  if [ -f "$HOME/Library/LaunchAgents/$label.plist" ]; then
    if launchctl kickstart -k "$UID_DOMAIN/$label" >/dev/null 2>&1; then ok "restarted $label"; fi
  fi
done

case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) warn "$BIN_DIR isn't on your PATH. Add it:  echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> ~/.zshrc" ;;
esac

if ! command -v ollama >/dev/null 2>&1 && [ ! -d /Applications/Ollama.app ]; then
  warn "macflock runs models with Ollama, which isn't installed yet:"
  say "    brew install ollama && brew services start ollama"
  say "    ollama pull nomic-embed-text"
fi
if [ "$ARCH" = "arm64" ] && ! command -v mlx_lm.server >/dev/null 2>&1 && [ ! -x "$HOME/.local/bin/mlx_lm.server" ]; then
  say "Optional, text generation on Apple's MLX:  uv tool install mlx-lm"
fi

say ""
if [ "$MODE" = "cli" ] || [ "$ARCH" != "arm64" ]; then
  say "Next:  macflock server            (on one Mac)"
  say "       macflock join <token>      (on the others)"
else
  open "$APP" || true
  say "macflock is in your menu bar. Start a pool there, or join one with its token."
  say "Terminal fans:  macflock help"
fi
say ""
