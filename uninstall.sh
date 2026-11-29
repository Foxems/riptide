#!/usr/bin/env sh
# Riptide uninstaller for Linux and macOS.
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/Foxemsx/riptide/main/uninstall.sh | sh
#   sh uninstall.sh [--purge] [--yes]

set -eu

BIN_NAME="riptide"
PURGE=0
ASSUME_YES=0

if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  C_RESET="$(printf '\033[0m')"
  C_BOLD="$(printf '\033[1m')"
  C_CYAN="$(printf '\033[36m')"
  C_GREEN="$(printf '\033[32m')"
  C_YELLOW="$(printf '\033[33m')"
  C_RED="$(printf '\033[31m')"
  C_DIM="$(printf '\033[2m')"
else
  C_RESET="" C_BOLD="" C_CYAN="" C_GREEN="" C_YELLOW="" C_RED="" C_DIM=""
fi

info() { printf '%s==>%s %s\n' "$C_CYAN$C_BOLD" "$C_RESET" "$*"; }
ok()   { printf '%s✓%s %s\n' "$C_GREEN$C_BOLD" "$C_RESET" "$*"; }
warn() { printf '%s!%s %s\n' "$C_YELLOW$C_BOLD" "$C_RESET" "$*" >&2; }
die()  { printf '%s✕%s %s\n' "$C_RED$C_BOLD" "$C_RESET" "$*" >&2; exit 1; }

usage() {
  cat <<'EOF'
Uninstall riptide from Linux or macOS.

Usage:
  uninstall.sh [options]

Options:
  --purge      Also remove saved settings and speed-test history (riptide.db)
  -y, --yes    Skip confirmation prompts
  -h, --help   Show this help message
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --purge)
      PURGE=1
      shift
      ;;
    -y|--yes)
      ASSUME_YES=1
      shift
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      die "Unknown option: $1 (run with --help for usage)"
      ;;
  esac
done

config_dir() {
  if [ "$(uname -s)" = "Darwin" ]; then
    printf '%s/Library/Application Support/riptide' "$HOME"
  else
    printf '%s/riptide' "${XDG_CONFIG_HOME:-$HOME/.config}"
  fi
}

find_binaries() {
  candidates=""
  if found="$(command -v "$BIN_NAME" 2>/dev/null || true)" && [ -n "$found" ]; then
    candidates="$found"
  fi
  for p in \
    "${RIPTIDE_INSTALL_DIR:-}" \
    "${XDG_BIN_HOME:-$HOME/.local/bin}/$BIN_NAME" \
    "/usr/local/bin/$BIN_NAME" \
    "${GOPATH:-$HOME/go}/bin/$BIN_NAME"
  do
    [ -n "$p" ] || continue
    case "$p" in
      *"/$BIN_NAME") target="$p" ;;
      *)             target="$p/$BIN_NAME" ;;
    esac
    if [ -e "$target" ] || [ -L "$target" ]; then
      candidates="$(printf '%s\n%s' "$candidates" "$target")"
    fi
  done

  printf '%s\n' "$candidates" | awk 'NF && !seen[$0]++'
}

clean_shell_profile() {
  rc="$1"
  [ -f "$rc" ] || return 0
  grep -q '# riptide$' "$rc" 2>/dev/null || return 0

  tmp="${rc}.riptide.tmp.$$"
  grep -v '# riptide$' "$rc" > "$tmp" || true
  mv -f "$tmp" "$rc"
  ok "Cleaned PATH entry from $rc"
}

main() {
  printf '\n%s≈ riptide uninstaller%s\n\n' "$C_CYAN$C_BOLD" "$C_RESET"

  bins="$(find_binaries)"
  cfg="$(config_dir)"

  if [ -z "$bins" ] && [ ! -d "$cfg" ]; then
    info "riptide does not appear to be installed."
    exit 0
  fi

  if [ -n "$bins" ]; then
    printf 'Binaries to remove:\n'
    printf '%s\n' "$bins" | while IFS= read -r b; do
      printf '  %s•%s %s\n' "$C_DIM" "$C_RESET" "$b"
    done
  fi
  if [ "$PURGE" -eq 1 ] && [ -d "$cfg" ]; then
    printf 'Config & history to remove:\n'
    printf '  %s•%s %s\n' "$C_DIM" "$C_RESET" "$cfg"
  fi
  printf '\n'

  if [ "$ASSUME_YES" -eq 0 ] && [ -t 0 ]; then
    printf 'Proceed with uninstall? [y/N] '
    read -r ans
    case "$ans" in
      y|Y|yes|YES) ;;
      *) info "Uninstall cancelled."; exit 0 ;;
    esac
  fi

  if [ -n "$bins" ]; then
    printf '%s\n' "$bins" | while IFS= read -r b; do
      if rm -f "$b" 2>/dev/null; then
        ok "Removed $b"
      else
        warn "Could not remove $b (try running with elevated permissions or remove manually)"
      fi
    done
  fi

  for rc in "$HOME/.bashrc" "$HOME/.bash_profile" "$HOME/.zshrc" "$HOME/.profile"; do
    clean_shell_profile "$rc"
  done
  fish_conf="$HOME/.config/fish/conf.d/riptide.fish"
  if [ -f "$fish_conf" ]; then
    rm -f "$fish_conf"
    ok "Removed $fish_conf"
  fi

  if [ "$PURGE" -eq 1 ]; then
    if [ -d "$cfg" ]; then
      rm -rf "$cfg"
      ok "Removed config and database ($cfg)"
    fi
  elif [ -d "$cfg" ]; then
    printf '\n%sKept config & history at:%s %s\n' "$C_DIM" "$C_RESET" "$cfg"
    printf '%sRe-run with --purge to remove saved data as well.%s\n' "$C_DIM" "$C_RESET"
  fi

  printf '\n'
  ok "riptide uninstalled."
  printf '\n'
}

main "$@"
