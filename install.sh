#!/usr/bin/env sh
# Riptide installer for Linux and macOS.
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/Foxemsx/riptide/main/install.sh | sh
#   sh install.sh [--version vX.Y.Z] [--dir /path/to/bin] [--from-source] [--no-path]

set -eu

REPO="Foxemsx/riptide"
BIN_NAME="riptide"
INSTALL_DIR="${RIPTIDE_INSTALL_DIR:-${XDG_BIN_HOME:-$HOME/.local/bin}}"
VERSION="${RIPTIDE_VERSION:-}"
FROM_SOURCE=0
MODIFY_PATH=1

# Formatting helpers (disabled when NO_COLOR is set or stdout is not a TTY).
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
Install riptide on Linux or macOS.

Usage:
  install.sh [options]

Options:
  --version <tag>   Install a specific release tag (e.g. v2.0.0)
  --dir <path>      Install directory (default: ~/.local/bin)
  --from-source     Build from source using a local Go toolchain
  --no-path         Do not modify shell profile files
  -h, --help        Show this help message
EOF
}

while [ "$#" -gt 0 ]; do
  case "$1" in
    --version)
      [ "$#" -ge 2 ] || die "--version requires an argument"
      VERSION="$2"
      shift 2
      ;;
    --dir)
      [ "$#" -ge 2 ] || die "--dir requires an argument"
      INSTALL_DIR="$2"
      shift 2
      ;;
    --from-source)
      FROM_SOURCE=1
      shift
      ;;
    --no-path)
      MODIFY_PATH=0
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

need_cmd() {
  command -v "$1" >/dev/null 2>&1 || die "Required command '$1' was not found on PATH."
}

detect_os() {
  case "$(uname -s)" in
    Linux)  printf 'linux' ;;
    Darwin) printf 'darwin' ;;
    *)      die "Unsupported OS: $(uname -s). Use install.ps1 on Windows." ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  printf 'amd64' ;;
    aarch64|arm64) printf 'arm64' ;;
    *)             die "Unsupported architecture: $(uname -m). Supported: amd64, arm64." ;;
  esac
}

verify_sha256() {
  file="$1"
  expected="$2"
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$file" | awk '{print $1}')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$file" | awk '{print $1}')"
  else
    warn "Neither sha256sum nor shasum found; skipping checksum verification."
    return 0
  fi
  [ "$actual" = "$expected" ] || die "Checksum mismatch for $(basename "$file") (expected $expected, got $actual)"
}

resolve_latest_version() {
  tag="$(curl -fsSL -H 'Accept: application/vnd.github+json' \
    "https://api.github.com/repos/$REPO/releases/latest" 2>/dev/null \
    | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' \
    | head -n 1 || true)"
  printf '%s' "$tag"
}

install_from_release() {
  os="$1"
  arch="$2"
  tag="$3"
  tmpdir="$4"

  archive="${BIN_NAME}-${os}-${arch}.tar.gz"
  base_url="https://github.com/$REPO/releases/download/$tag"

  info "Downloading riptide $tag ($os/$arch)…"
  curl -fsSL "$base_url/$archive" -o "$tmpdir/$archive" || return 1

  if curl -fsSL "$base_url/checksums.txt" -o "$tmpdir/checksums.txt" 2>/dev/null; then
    expected="$(awk -v f="$archive" '$2 == f || $2 == ("*" f) { print $1; exit }' "$tmpdir/checksums.txt")"
    if [ -n "$expected" ]; then
      verify_sha256 "$tmpdir/$archive" "$expected"
      ok "Verified SHA-256 checksum"
    fi
  fi

  tar -C "$tmpdir" -xzf "$tmpdir/$archive" || die "Failed to extract $archive"

  bin_src="$(find "$tmpdir" -type f -name "$BIN_NAME" | head -n 1)"
  [ -n "$bin_src" ] || die "Archive did not contain '$BIN_NAME'"

  mkdir -p "$INSTALL_DIR"
  cp "$bin_src" "$INSTALL_DIR/$BIN_NAME.tmp.$$"
  chmod 755 "$INSTALL_DIR/$BIN_NAME.tmp.$$"
  mv -f "$INSTALL_DIR/$BIN_NAME.tmp.$$" "$INSTALL_DIR/$BIN_NAME"
  return 0
}

install_from_source() {
  ref="${1:-latest}"
  command -v go >/dev/null 2>&1 || die "Go toolchain not found. Install Go 1.23+ or download a release binary."
  info "Building riptide ($ref) from source with $(go version | awk '{print $3}')…"
  mkdir -p "$INSTALL_DIR"
  GOBIN="$INSTALL_DIR" go install "github.com/$REPO/cmd/$BIN_NAME@$ref" \
    || GOBIN="$INSTALL_DIR" go install "github.com/$REPO/cmd/$BIN_NAME@main" \
    || die "go install failed"
}

path_contains() {
  case ":$PATH:" in
    *":$1:"*) return 0 ;;
    *)        return 1 ;;
  esac
}

append_path_line() {
  rc="$1"
  line="$2"
  if [ -f "$rc" ] && grep -qF "$INSTALL_DIR" "$rc" 2>/dev/null; then
    return 0
  fi
  mkdir -p "$(dirname "$rc")"
  printf '\n%s # riptide\n' "$line" >> "$rc"
  ok "Added $INSTALL_DIR to $rc"
}

configure_path() {
  if [ "$MODIFY_PATH" -eq 0 ] || path_contains "$INSTALL_DIR"; then
    return 0
  fi

  shell_name="$(basename "${SHELL:-sh}")"
  case "$shell_name" in
    fish)
      fish_conf="$HOME/.config/fish/conf.d/riptide.fish"
      mkdir -p "$(dirname "$fish_conf")"
      printf 'fish_add_path "%s"\n' "$INSTALL_DIR" > "$fish_conf"
      ok "Added $INSTALL_DIR to $fish_conf"
      ;;
    zsh)
      append_path_line "$HOME/.zshrc" "export PATH=\"$INSTALL_DIR:\$PATH\""
      ;;
    bash)
      if [ "$(uname -s)" = "Darwin" ] && [ -f "$HOME/.bash_profile" ]; then
        append_path_line "$HOME/.bash_profile" "export PATH=\"$INSTALL_DIR:\$PATH\""
      else
        append_path_line "$HOME/.bashrc" "export PATH=\"$INSTALL_DIR:\$PATH\""
      fi
      ;;
    *)
      append_path_line "$HOME/.profile" "export PATH=\"$INSTALL_DIR:\$PATH\""
      ;;
  esac
}

main() {
  need_cmd curl
  need_cmd tar

  os="$(detect_os)"
  arch="$(detect_arch)"

  TMPDIR_WORK="$(mktemp -d "${TMPDIR:-/tmp}/riptide-install.XXXXXX")"
  trap 'rm -rf "$TMPDIR_WORK"' EXIT INT TERM

  printf '\n%s≈ riptide installer%s %s(%s/%s)%s\n\n' "$C_CYAN$C_BOLD" "$C_RESET" "$C_DIM" "$os" "$arch" "$C_RESET"

  if [ "$FROM_SOURCE" -eq 1 ]; then
    install_from_source "${VERSION:-latest}"
  else
    tag="$VERSION"
    if [ -z "$tag" ]; then
      tag="$(resolve_latest_version)"
    fi
    if [ -n "$tag" ]; then
      if ! install_from_release "$os" "$arch" "$tag" "$TMPDIR_WORK"; then
        warn "Prebuilt archive unavailable for $tag ($os/$arch); falling back to source build."
        install_from_source "$tag"
      fi
    else
      warn "No published release found; falling back to source build."
      install_from_source "latest"
    fi
  fi

  configure_path

  installed_ver="$("$INSTALL_DIR/$BIN_NAME" --version 2>/dev/null || printf '%s' "$BIN_NAME")"
  printf '\n'
  ok "Installed $installed_ver to $INSTALL_DIR/$BIN_NAME"

  if ! path_contains "$INSTALL_DIR"; then
    printf '\n%sRestart your shell or run:%s\n' "$C_DIM" "$C_RESET"
    printf '  export PATH="%s:$PATH"\n' "$INSTALL_DIR"
  fi
  printf '\nRun %sriptide%s to launch.\n\n' "$C_BOLD" "$C_RESET"
}

main "$@"
