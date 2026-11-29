#!/usr/bin/env sh
# Offline integration test: all shell profiles, receipts, binaries and DBs
# are disposable. curl and go never contact a service or run a downloaded file.
set -eu
repo=$(pwd)
root=$(mktemp -d)
trap 'rm -rf "$root"' EXIT
cd "$root"
export HOME="$root/home" XDG_CONFIG_HOME=relative SHELL=/bin/fish
unset RIPTIDE_INSTALL_DIR RIPTIDE_VERSION XDG_BIN_HOME
export FIX="$root/fixture"
REAL_MV=$(command -v mv)
export REAL_MV
mkdir -p "$FIX/riptide-linux-amd64" "$root/mock" "$HOME/.config/fish/conf.d"
export PATH="$root/mock:$PATH"
cat > "$root/mock/uname" <<'EOF'
#!/bin/sh
case $1 in -s) echo Linux;; -m) echo x86_64;; *) exit 1;; esac
EOF
cat > "$root/mock/curl" <<'EOF'
#!/bin/sh
set -eu
while [ "$#" -gt 1 ]; do
  if [ "$1" = -o ]; then out=$2; shift 2; else shift; fi
done
case $1 in
  */checksums.txt) cp "$FIX/checksums.txt" "$out"; printf '%s' "${SUM_STATUS:-200}";;
  */riptide-linux-amd64.tar.gz) cp "$FIX/archive" "$out"; printf '%s' "${ARCHIVE_STATUS:-200}";;
  *) exit 1;;
esac
EOF
cat > "$root/mock/go" <<'EOF'
#!/bin/sh
echo "$*" >> "$FIX/go-calls"
exit 1
EOF
cat > "$root/mock/mv" <<'EOF'
#!/bin/sh
if [ "${FAIL_MOVE:-0}" = 1 ]; then exit 1; fi
case ${3:-} in
  */riptide) [ "${FAIL_BINARY:-0}" = 0 ] || exit 1;;
  */install.receipt)
    if [ "${FAIL_FINAL:-0}" = 1 ] && [ "$(wc -l < "$2")" -eq 3 ]; then exit 1; fi
    if [ "${FAIL_PATH_COMMIT:-0}" = 1 ] && grep -Fxq '.config/fish/conf.d/riptide.fish' "$2"; then exit 1; fi;;
esac
exec "$REAL_MV" "$@"
EOF
chmod +x "$root/mock/"*
package_fixture() {
tar -C "$FIX" -czf "$FIX/archive" riptide-linux-amd64
if command -v sha256sum >/dev/null; then sum=$(sha256sum < "$FIX/archive"); else sum=$(shasum -a 256 < "$FIX/archive"); fi
printf '%s  %s\n' "${sum%% *}" riptide-linux-amd64.tar.gz > "$FIX/good"
}
echo 'fixture, not an executable program' > "$FIX/riptide-linux-amd64/riptide"
package_fixture
install_fixture() { sh "$repo/install.sh" --version v2.3.4 --dir "$root/custom bin"; }
fail() { echo "fixture: $*" >&2; exit 1; }
cfg=$HOME/.config/riptide
dest="$root/custom bin/riptide"
profile=$HOME/.config/fish/conf.d/riptide.fish
echo '# user settings' > "$profile"
chmod 640 "$profile"
cp "$FIX/good" "$FIX/checksums.txt"
# Both the script body alone and a partially delivered final invocation
# must be inert, even with valid arguments, a valid archive and --yes.
sed '$d' "$repo/install.sh" > "$FIX/truncated"
sh "$FIX/truncated" --version v2.3.4 --dir "$root/custom bin"
sed '$s/.$//' "$repo/install.sh" > "$FIX/truncated"
if sh "$FIX/truncated" --version v2.3.4 --dir "$root/custom bin"; then fail "partial invocation accepted"; fi
[ ! -e "$cfg" ] && [ ! -e "$root/custom bin" ] || fail "truncated installer had side effects"
if (SUM_STATUS=404; export SUM_STATUS; install_fixture); then fail "missing manifest accepted"; fi
cat "$FIX/good" "$FIX/good" > "$FIX/checksums.txt"
if install_fixture; then fail "duplicate digest accepted"; fi
echo 'invalid  riptide-linux-amd64.tar.gz' > "$FIX/checksums.txt"
if install_fixture; then fail "malformed digest accepted"; fi
[ ! -e "$dest" ] || fail "installed before verifying"
if (ARCHIVE_STATUS=503; export ARCHIVE_STATUS; install_fixture); then fail "503 reported success"; fi
[ ! -e "$FIX/go-calls" ] || fail "source fallback on server or checksum error"
if (ARCHIVE_STATUS=404; export ARCHIVE_STATUS; install_fixture); then fail "failed pinned source install succeeded"; fi
[ "$(cat "$FIX/go-calls")" = 'install github.com/Foxemsx/riptide/cmd/riptide@v2.3.4' ] || fail "mutable fallback"
cp "$FIX/good" "$FIX/checksums.txt"
if (FAIL_MOVE=1; export FAIL_MOVE; install_fixture); then fail "ignored publication failure"; fi
[ ! -e "$dest" ] || fail "published despite failed move"
install_fixture
cmp "$dest" "$FIX/riptide-linux-amd64/riptide"
install_fixture
cp "$dest" "$FIX/original"
echo 'second fixture build' > "$FIX/riptide-linux-amd64/riptide"
package_fixture
cp "$FIX/good" "$FIX/checksums.txt"
if (FAIL_BINARY=1; export FAIL_BINARY; install_fixture); then fail "ignored binary publication failure"; fi
cmp "$dest" "$FIX/original"
[ "$(wc -l < "$cfg/install.receipt")" -eq 4 ] || fail "missing recovery state"
echo 'user replacement' > "$dest"
if install_fixture; then fail "overwrote replacement during recovery"; fi
[ "$(cat "$dest")" = 'user replacement' ] || fail "replacement changed"
cp "$FIX/original" "$dest"
if (FAIL_FINAL=1; export FAIL_FINAL; install_fixture); then fail "ignored receipt commit failure"; fi
cmp "$dest" "$FIX/riptide-linux-amd64/riptide"
[ "$(wc -l < "$cfg/install.receipt")" -eq 4 ] || fail "lost recovery state"
install_fixture
[ "$(wc -l < "$cfg/install.receipt")" -eq 3 ] || fail "retry did not finalize receipt"
printf '%064d  %s\n' 0 riptide-linux-amd64.tar.gz > "$FIX/checksums.txt"
if install_fixture; then fail "invalid update checksum accepted"; fi
cmp "$dest" "$FIX/riptide-linux-amd64/riptide"
cp "$FIX/good" "$FIX/checksums.txt"
echo user-file > "$cfg/extra"
echo db > "$cfg/riptide.db"
echo sidecar > "$cfg/riptide.db-shm"
sed '$d' "$repo/uninstall.sh" > "$FIX/truncated"
sh "$FIX/truncated" --yes --purge
sed '$s/.$//' "$repo/uninstall.sh" > "$FIX/truncated"
if sh "$FIX/truncated" --yes --purge; then fail "partial uninstall invocation accepted"; fi
[ -f "$dest" ] && [ -f "$cfg/riptide.db" ] || fail "truncated uninstall had side effects"
if sh "$repo/uninstall.sh" --purge < /dev/null; then fail "auto-confirmed"; fi
[ -f "$dest" ] && [ -f "$cfg/riptide.db" ] || fail "noninteractive side effects"
echo changed > "$dest"
if sh "$repo/uninstall.sh" --yes; then fail "removed changed binary"; fi
cp "$FIX/riptide-linux-amd64/riptide" "$dest"
sh "$repo/uninstall.sh" --yes --purge --dir "$root/custom bin"
[ -f "$cfg/extra" ] && [ ! -e "$dest" ] && [ ! -e "$cfg/riptide.db" ] && [ ! -e "$cfg/riptide.db-shm" ] || fail "unexpected removal set"
[ "$(cat "$profile")" = '# user settings' ] || fail "user fish config changed"
echo unowned > "$dest"
if install_fixture; then fail "overwrote unowned binary"; fi
[ "$(cat "$dest")" = unowned ] || fail "changed unowned binary"
if FAIL_PATH_COMMIT=1 sh "$repo/install.sh" --version v2.3.4 --dir "$root/path-failure"; then fail "ignored profile receipt failure"; fi
grep -Fxq 'pending:.config/fish/conf.d/riptide.fish' "$cfg/install.receipt" || fail "no PATH recovery warning state"
cp "$profile" "$FIX/after-path-edit"
sh "$repo/uninstall.sh" --yes
cmp "$profile" "$FIX/after-path-edit"
# Restore only this test's disposable fish fixture.
echo '# user settings' > "$profile"
mv "$profile" "$root/user-fish"
ln -s "$root/user-fish" "$profile"
sh "$repo/install.sh" --version v2.3.4 --dir "$root/second"
sh "$repo/uninstall.sh" --yes
[ -L "$profile" ] && [ "$(cat "$root/user-fish")" = '# user settings' ] || fail "symlinked profile changed"
echo "POSIX installer fixtures passed."
