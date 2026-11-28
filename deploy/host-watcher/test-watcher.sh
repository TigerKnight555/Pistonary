#!/bin/sh
# Testet pistonary-selfupdate-watcher.sh mit einem Wegwerf-Repo und einem
# Docker-Ersatz. Als root ausführen (runuser), z. B. in WSL:
#   wsl -u root -- sh deploy/host-watcher/test-watcher.sh
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
WATCHER="$HERE/pistonary-selfupdate-watcher.sh"
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
FAILS=0
ok()   { echo "ok   $1"; }
fail() { echo "FAIL $1"; FAILS=$((FAILS + 1)); }

git init -q "$T/origin"
git -C "$T/origin" -c user.email=t@example.org -c user.name=T commit -q --allow-empty -m eins
git -C "$T/origin" tag v2.0.0
git -C "$T/origin" -c user.email=t@example.org -c user.name=T commit -q --allow-empty -m zwei
git -C "$T/origin" tag v2.0.1
git clone -q "$T/origin" "$T/repo"
git -C "$T/repo" checkout -q v2.0.0

# Docker-Ersatz: protokolliert Aufruf und Version, Exit-Code steuerbar
cat >"$T/docker" <<'EOF'
#!/bin/sh
echo "$PISTONARY_VERSION $*" >>"$DOCKER_CALLS"
exit "${DOCKER_EXIT:-0}"
EOF
chmod +x "$T/docker"

run() { # $1 = Inhalt der Signaldatei
  printf '%s\n' "$1" >"$T/selfupdate.request"
  PISTONARY_SIGNAL_FILE="$T/selfupdate.request" PISTONARY_REPO_DIR="$T/repo" \
    PISTONARY_UPDATE_LOG="$T/log" PISTONARY_DOCKER="$T/docker" DOCKER_CALLS="$T/calls" \
    DOCKER_EXIT="${DOCKER_EXIT:-0}" sh "$WATCHER" || true
}
head_tag() { git -C "$T/repo" describe --tags --exact-match 2>/dev/null || echo none; }

: >"$T/calls"
run 'v2.0.0;reboot'
[ ! -s "$T/calls" ] && [ "$(head_tag)" = v2.0.0 ] && ok "ungültiger Tag abgelehnt" || fail "ungültiger Tag abgelehnt"

run 'v9.9.9'
[ ! -s "$T/calls" ] && [ "$(head_tag)" = v2.0.0 ] && ok "unbekannter Tag abgelehnt" || fail "unbekannter Tag abgelehnt"

printf 'v2.0.1\n' >"$T/selfupdate.request"
touch -d '20 minutes ago' "$T/selfupdate.request"
PISTONARY_SIGNAL_FILE="$T/selfupdate.request" PISTONARY_REPO_DIR="$T/repo" PISTONARY_UPDATE_LOG="$T/log" \
  PISTONARY_DOCKER="$T/docker" DOCKER_CALLS="$T/calls" sh "$WATCHER" || true
[ ! -e "$T/selfupdate.request" ] && [ ! -s "$T/calls" ] && ok "veraltete Signaldatei verworfen" || fail "veraltete Signaldatei verworfen"

DOCKER_EXIT=1 run 'v2.0.1'
[ "$(head_tag)" = v2.0.0 ] && grep -q '^v2.0.1 compose up -d --build pistonary$' "$T/calls" \
  && ok "fehlgeschlagener Build setzt Repo zurück" || fail "fehlgeschlagener Build setzt Repo zurück"

: >"$T/calls"
run 'v2.0.1'
[ "$(head_tag)" = v2.0.1 ] && grep -q '^v2.0.1 compose up -d --build pistonary$' "$T/calls" && [ ! -e "$T/selfupdate.request" ] \
  && ok "gültiges Update ausgecheckt und gebaut" || fail "gültiges Update ausgecheckt und gebaut"

[ "$FAILS" -eq 0 ] && echo "Alle Tests bestanden." || { echo "$FAILS Test(s) fehlgeschlagen"; cat "$T/log"; exit 1; }
