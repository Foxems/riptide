#!/usr/bin/env sh
main() {
set -eu
umask 077
die() { printf 'riptide: %s\n' "$*" >&2; exit 1; }
case $HOME in /|/*/../*|*/..) die "invalid HOME";; /*) ;; *) die "HOME must be absolute";; esac
purge=0 yes=0 dir=${RIPTIDE_INSTALL_DIR:-}
while [ "$#" -gt 0 ]; do
  case $1 in
    --purge) purge=1; shift;;
    --yes|-y) yes=1; shift;;
    --dir) dir=${2:?--dir requires a directory}; shift 2;;
    --help|-h) echo "uninstall.sh [--dir RECEIPTED_DIR] [--purge] [--yes]"; exit;;
    *) die "unknown option: $1";;
  esac
done
case $(uname -s) in
  Linux) case ${XDG_CONFIG_HOME:-} in /*) base=$XDG_CONFIG_HOME;; *) base=$HOME/.config;; esac;;
  Darwin) base="$HOME/Library/Application Support";;
  *) die "unsupported OS";;
esac
cfg=$base/riptide
receipt=$cfg/install.receipt
[ ! -L "$cfg" ] && [ ! -L "$receipt" ] || die "refusing symlinked install state"
for path in "$cfg" "$receipt"; do
  [ -e "$path" ] || continue
  meta=$(stat -c '%u %a' "$path" 2>/dev/null || stat -f '%u %Lp' "$path") || die "cannot inspect install state"
  [ "${meta%% *}" = "$(id -u)" ] || die "foreign install state"
  case ${meta#* } in *[2367]?|*[2367]) die "insecure install state permissions";; esac
done
if [ -e "$receipt" ]; then
  [ -f "$receipt" ] || die "invalid receipt"
  [ "$(wc -c < "$receipt")" -le 16384 ] || die "oversized receipt"
  lines=$(wc -l < "$receipt")
  [ "$lines" -eq 3 ] || [ "$lines" -eq 4 ] || die "invalid receipt"
  previous=''
  {
    IFS= read -r owned; IFS= read -r expected; IFS= read -r profile
    if [ "$lines" -eq 4 ]; then
      IFS= read -r previous
      case $previous in *[!a-f0-9]*) die "invalid previous digest";; esac
      [ "${#previous}" = 64 ] || die "invalid previous digest"
    fi
  } < "$receipt"
  case $owned in /*) ;; *) die "invalid receipt directory";; esac
  case $owned in *[!a-zA-Z0-9./_\ +-]*|/|*/../*|*/..|*/./*|*/.|*//*|*/) die "invalid receipt directory";; esac
  case $expected in *[!a-f0-9]*) die "invalid digest";; esac
  [ "${#expected}" = 64 ] || die "invalid digest"
  if [ -n "$dir" ]; then
    dir=$(CDPATH='' cd -P "$dir" && pwd -P)
    [ "$dir" = "$owned" ] || die "--dir does not match receipt"
  fi
  dest=$owned/riptide
  if [ -e "$dest" ] || [ -L "$dest" ]; then
    [ ! -L "$dest" ] && [ -f "$dest" ] && [ "$(CDPATH='' cd -P "$owned" && pwd -P)" = "$owned" ] || die "install path changed"
    if command -v sha256sum >/dev/null; then actual=$(sha256sum < "$dest")
    else actual=$(shasum -a 256 < "$dest"); fi
    sum=${actual%% *}
    [ "$sum" = "$expected" ] || { [ -n "$previous" ] && [ "$sum" = "$previous" ]; } || die "binary changed since installation; leaving it alone"
  fi
  line="export PATH='$owned':\"\$PATH\" # riptide"
  case ${profile#pending:} in
    none|.profile|.bashrc|.zshrc|.bash_profile) ;;
    .config/fish/conf.d/riptide.fish) line="set -gx PATH '$owned' \$PATH # riptide";;
    *) die "invalid receipt profile";;
  esac
  case $profile in pending:*)
    printf 'Interrupted PATH change: inspect %s/%s manually. Not editing it.\n' "$HOME" "${profile#pending:}" >&2
    profile=none;;
  esac
  printf 'Installer-owned binary: %s\n' "$dest"
else
  echo "No installer receipt. For Go, manual or package-managed installs, use the original installation method."
  [ "$purge" = 1 ] || exit 1
fi
[ "$purge" = 0 ] || printf 'Remove riptide.db and SQLite sidecars from %s\n' "$cfg"
if [ "$yes" = 0 ]; then
  [ -t 0 ] || die "confirmation requires a terminal or --yes"
  printf 'Proceed? [y/N] '
  IFS= read -r ans || exit 1
  case $ans in y|Y|yes|YES) ;; *) exit 1;; esac
fi
if [ -f "$receipt" ]; then
  rc=$HOME/$profile
  if [ "$profile" != none ] && [ -L "$rc" ]; then
    die "profile became a symlink; inspect before uninstalling"
  elif [ "$profile" != none ] && [ -f "$rc" ]; then
    tmp=$(mktemp "${rc}.riptide.XXXXXXXX")
    trap 'rm -f "$tmp"' EXIT
    trap 'exit 1' HUP INT TERM
    cp -p "$rc" "$tmp"
    # Only remove a unique, literal, receipted line. Leave the file itself.
    n=$(RIPTIDE_LINE=$line awk '$0==ENVIRON["RIPTIDE_LINE"] {n++} END {print n+0}' "$rc")
    case $n in
      0) :;;
      1) RIPTIDE_LINE=$line awk '$0!=ENVIRON["RIPTIDE_LINE"]' "$rc" > "$tmp"
         mv -f "$tmp" "$rc";;
      *) die "ambiguous profile entry";;
    esac
  fi
  rm -f "$dest" "$receipt"
fi
if [ "$purge" = 1 ]; then
  for suffix in '' -wal -shm -journal; do rm -f "$cfg/riptide.db$suffix"; done
  rmdir "$cfg" 2>/dev/null || :
fi
echo "Done."
}
{ main "$@"; }
