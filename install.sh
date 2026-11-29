#!/usr/bin/env sh
# Standalone Linux/macOS installer. Never source the receipt as shell code.
main() {
set -eu
umask 077
repo=Foxems/riptide
dir=${RIPTIDE_INSTALL_DIR:-${XDG_BIN_HOME:-"$HOME/.local/bin"}}
version=${RIPTIDE_VERSION:-}
source_build=0
edit_path=1
die() { printf 'riptide: %s\n' "$*" >&2; exit 1; }
case $HOME in /|/*/../*|*/..) die "invalid HOME";; /*) ;; *) die "HOME must be absolute";; esac
while [ "$#" -gt 0 ]; do
  case $1 in
    --dir) dir=${2:?--dir requires an absolute directory}; shift 2;;
    --version) version=${2:?--version requires a tag}; shift 2;;
    --from-source) source_build=1; shift;;
    --no-path) edit_path=0; shift;;
    -h|--help) echo "install.sh [--version TAG] [--dir ABSOLUTE_DIR] [--from-source] [--no-path]"; exit;;
    *) die "unknown option: $1";;
  esac
done
case $(uname -s) in
  Linux) os=linux; case ${XDG_CONFIG_HOME:-} in /*) base=$XDG_CONFIG_HOME;; *) base=$HOME/.config;; esac;;
  Darwin) os=darwin; base="$HOME/Library/Application Support";;
  *) die "unsupported OS";;
esac
case $(uname -m) in amd64|x86_64) arch=amd64;; arm64|aarch64) arch=arm64;; *) die "unsupported architecture";; esac
cfg=$base/riptide
receipt=$cfg/install.receipt
case $dir in /*) ;; *) die "--dir must be absolute";; esac
valid_dir() {
  # Deliberately narrow: this literal may also become part of shell/fish syntax.
  case $1 in *[!a-zA-Z0-9./_\ +-]*|/|*/../*|*/..) die "unsupported install directory";; esac
}
valid_dir "$dir"
valid_tag() { case $1 in ''|.|..|*[!a-zA-Z0-9._+-]*) die "invalid version";; esac; }
[ -z "$version" ] || valid_tag "$version"
digest() {
  if command -v sha256sum >/dev/null; then sum=$(sha256sum < "$1")
  elif command -v shasum >/dev/null; then sum=$(shasum -a 256 < "$1")
  else die "SHA-256 tool required"; fi || die "SHA-256 failed"
  sum=${sum%% *}
  case $sum in *[!0-9a-f]*) die "invalid SHA-256 output";; esac
  [ "${#sum}" = 64 ] || die "invalid SHA-256 output"
  printf '%s\n' "$sum"
}
[ ! -L "$cfg" ] && [ ! -L "$receipt" ] || die "refusing symlinked install state"
mkdir -p "$dir" "$cfg"
private_state() {
  # GNU and BSD stat. Never trust a receipt writable by another account.
  meta=$(stat -c '%u %a' "$1" 2>/dev/null || stat -f '%u %Lp' "$1") || die "cannot inspect install state"
  [ "${meta%% *}" = "$(id -u)" ] || die "foreign install state"
  case ${meta#* } in *[2367]?|*[2367]) die "insecure install state permissions";; esac
}
private_state "$cfg"
[ ! -e "$receipt" ] || private_state "$receipt"
dir=$(CDPATH='' cd -P "$dir" && pwd -P)
valid_dir "$dir"
dest=$dir/riptide
profile=none
expected='' previous='' observed=''
valid_digest() {
  case $1 in *[!0-9a-f]*) die "invalid receipt digest";; esac
  [ "${#1}" = 64 ] || die "invalid receipt digest"
}
if [ -e "$receipt" ]; then
  [ -f "$receipt" ] || die "invalid receipt"
  [ "$(wc -c < "$receipt")" -le 16384 ] || die "oversized receipt"
  lines=$(wc -l < "$receipt")
  if [ "$lines" -eq 4 ]; then
    previous=$(sed -n '4p' "$receipt")
    valid_digest "$previous"
  elif [ "$lines" -ne 3 ]; then die "invalid receipt"; fi
  [ "$(sed -n '1p' "$receipt")" = "$dir" ] || die "uninstall the previous directory first"
  expected=$(sed -n '2p' "$receipt")
  valid_digest "$expected"
  profile=$(sed -n '3p' "$receipt")
  case ${profile#pending:} in none|.bashrc|.bash_profile|.zshrc|.profile|.config/fish/conf.d/riptide.fish) ;; *) die "invalid profile receipt";; esac
  case $profile in pending:*)
    printf 'Interrupted profile update: inspect %s/%s. Leaving existing lines alone.\n' "$HOME" "${profile#pending:}" >&2
    profile=none;;
  esac
fi
if [ -e "$dest" ] || [ -L "$dest" ]; then
  [ -f "$receipt" ] && [ -f "$dest" ] && [ ! -L "$dest" ] || die "refusing to replace an unowned install"
  observed=$(digest "$dest")
  [ "$observed" = "$expected" ] || [ "$observed" = "$previous" ] || die "installed binary changed; inspect before replacing"
fi
work=$(mktemp -d "$dir/.riptide-install.XXXXXXXX")
new_receipt=''
trap 'rm -rf "$work"; if [ -n "$new_receipt" ]; then rm -f "$new_receipt"; fi' EXIT
trap 'exit 1' INT TERM HUP
download() {
  # HTTP status is handled separately: only a real 404 allows source fallback.
  code=$(curl --proto '=https' --proto-redir '=https' -sSL --max-redirs 5 \
    --connect-timeout 10 --max-time 120 --max-filesize "$3" -o "$2" -w '%{http_code}' "$1") || return 1
  [ "$(wc -c < "$2")" -le "$3" ] || die "download too large"
  printf '%s' "$code"
}
if [ "$source_build" = 0 ] && [ -z "$version" ]; then
  status=$(download "https://api.github.com/repos/$repo/releases/latest" "$work/latest" 1048576)
  case $status in
    200) version=$(sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$work/latest"); valid_tag "$version";;
    404) source_build=1;;
    *) die "release API returned $status";;
  esac
fi
if [ "$source_build" = 0 ]; then
  archive=riptide-$os-$arch.tar.gz
  base_url=https://github.com/$repo/releases/download/$version
  status=$(download "$base_url/$archive" "$work/archive" 134217728)
  case $status in
    200)
      status=$(download "$base_url/checksums.txt" "$work/sums" 65536)
      [ "$status" = 200 ] || die "checksum download failed ($status)"
      expected=$(awk -v f="$archive" '{sub(/\r$/,"")} $NF==f || $NF=="*"f {
        if (NF!=2 || length($1)!=64 || $1~/[^0-9a-fA-F]/) exit 1
        n++; print tolower($1)
      } END {if (n!=1) exit 1}' "$work/sums") || die "missing, invalid or duplicate checksum"
      actual=$(digest "$work/archive")
      [ "$expected" = "$actual" ] || die "checksum mismatch"
      tar -xzOf "$work/archive" "riptide-$os-$arch/riptide" > "$work/riptide"
      ;;
    404) source_build=1;;
    *) die "archive download failed ($status)";;
  esac
fi
if [ "$source_build" = 1 ]; then
  command -v go >/dev/null || die "source install requires Go 1.25+"
  # The Go module path intentionally retains the original account name.
  GOBIN=$work go install "github.com/Foxemsx/riptide/cmd/riptide@${version:-latest}"
fi
[ -s "$work/riptide" ] || die "empty or missing binary"
actual=$(digest "$work/riptide")
chmod 755 "$work/riptide"
record() {
  new_receipt=$(mktemp "$cfg/.install.XXXXXXXX")
  printf '%s\n' "$dir" "$actual" "$profile" > "$new_receipt"
  if [ -n "$1" ]; then printf '%s\n' "$1" >> "$new_receipt"; fi
  mv -f "$new_receipt" "$receipt"
  new_receipt=''
}
# Write intent first. During replacement the receipt recognizes *only* the
# verified new digest and the old digest actually observed at this path.
# Either install or uninstall can resume after any failed atomic rename.
transition=''
if [ "$observed" != "$actual" ]; then transition=$observed; fi
record "$transition"
if [ -n "$observed" ]; then
  [ -f "$dest" ] && [ ! -L "$dest" ] && [ "$(digest "$dest")" = "$observed" ] || die "installed binary changed during download"
  mv -f "$work/riptide" "$dest"
else
  [ ! -e "$dest" ] && [ ! -L "$dest" ] || die "install target appeared during download"
  # BSD/GNU mv -n may report success when it skipped a competing file.
  mv -n "$work/riptide" "$dest"
  [ ! -e "$work/riptide" ] || die "install target appeared during publication"
fi
if [ -n "$transition" ]; then record ''; fi
case :$PATH: in *:"$dir":*) edit_path=0;; esac
if [ "$edit_path" = 1 ] && [ "$profile" = none ]; then
  shell=${SHELL:-sh}
  case ${shell##*/} in
    fish) profile=.config/fish/conf.d/riptide.fish;;
    zsh) profile=.zshrc;;
    bash) profile=.bashrc; if [ "$os" = darwin ] && [ -f "$HOME/.bash_profile" ]; then profile=.bash_profile; fi;;
    *) profile=.profile;;
  esac
  rc=$HOME/$profile
  line="export PATH='$dir':\"\$PATH\" # riptide"
  if [ "$profile" = .config/fish/conf.d/riptide.fish ]; then line="set -gx PATH '$dir' \$PATH # riptide"; fi
  if [ -L "$rc" ] || { [ -e "$rc" ] && [ ! -f "$rc" ]; }; then
    printf 'Not editing special profile %s; configure PATH manually.\n' "$rc" >&2
  else
    found=1
    if [ -f "$rc" ]; then
      if grep -Fxq "$line" "$rc"; then found=0; else found=$?; fi
    fi
    case $found in
      0) :;; # Preexisting line: do not claim it.
      1) profile="pending:$profile"
         record ''
         mkdir -p "$(dirname "$rc")"
         if [ -s "$rc" ] && [ -n "$(tail -c 1 "$rc")" ]; then printf '\n' >> "$rc"; fi
         printf '%s\n' "$line" >> "$rc"
         profile=${profile#pending:}
         record '';;
      *) die "could not inspect $rc";;
    esac
  fi
fi
printf 'Installed %s. Open a new shell or run the full path.\n' "$dest"
}
# Keep invocation in a complete parse unit, including its arguments.
{ main "$@"; }
