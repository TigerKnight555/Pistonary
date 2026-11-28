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
SIG="$T/selfupdate.request"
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
cat >"$T/docker" <<'EOT'
#!/bin/sh
echo "$PISTONARY_VERSION $*" >>"$DOCKER_CALLS"
exit "${DOCKER_EXIT:-0}"
EOT
chmod +x "$T/docker"

: >"$T/log"
# Watcher mit vorbereiteter Signaldatei starten; $1 = Exit-Code des Docker-Ersatzes
exec_watcher() {
  : >"$T/calls"
  PISTONARY_SIGNAL_FILE="$SIG" PISTONARY_REPO_DIR="$T/repo" \
    PISTONARY_UPDATE_LOG="$T/log" PISTONARY_DOCKER="$T/docker" DOCKER_CALLS="$T/calls" \
    DOCKER_EXIT="$1" sh "$WATCHER" || true
}
run() { # $1 = Inhalt der Signaldatei, $2 = Docker-Exit-Code
  printf '%s\n' "$1" >"$SIG"
  exec_watcher "$2"
}
head_tag() { git -C "$T/repo" describe --tags --exact-match 2>/dev/null || echo none; }
no_docker() { [ ! -s "$T/calls" ]; }
sig_gone() { [ ! -e "$SIG" ] && [ ! -L "$SIG" ]; }
logged() { grep -q -- "$1" "$T/log"; }

run 'v2.0.0;reboot' 0
no_docker && [ "$(head_tag)" = v2.0.0 ] && sig_gone && logged 'ungültiger Tag' \
  && ok "ungültiger Tag abgelehnt" || fail "ungültiger Tag abgelehnt"

run 'v9.9.9' 0
no_docker && [ "$(head_tag)" = v2.0.0 ] && sig_gone && logged 'Tag v9.9.9 existiert nicht' \
  && ok "unbekannter Tag abgelehnt" || fail "unbekannter Tag abgelehnt"

printf 'v2.0.1\n' >"$SIG"
touch -d '20 minutes ago' "$SIG"
exec_watcher 0
no_docker && sig_gone && logged 'Veraltete Signaldatei' \
  && ok "veraltete Signaldatei verworfen" || fail "veraltete Signaldatei verworfen"

# Symlink auf eine Geheimdatei: darf nie gelesen oder geloggt werden
printf 'GEHEIM-ZEILE\n' >"$T/secret"
ln -s "$T/secret" "$SIG"
exec_watcher 0
no_docker && sig_gone && [ -f "$T/secret" ] && ! grep -q GEHEIM "$T/log" \
  && logged 'keine reguläre Datei' \
  && ok "Symlink verworfen, Inhalt nicht gelesen" || fail "Symlink verworfen, Inhalt nicht gelesen"

# Verzeichnis statt Datei
mkdir "$SIG"
exec_watcher 0
no_docker && sig_gone && logged 'keine reguläre Datei' \
  && ok "Verzeichnis als Signaldatei entfernt" || fail "Verzeichnis als Signaldatei entfernt"

# Überlange Zeile: abgelehnt, im Log höchstens 32 Zeichen Tag-Text
LONG=$(printf 'a%.0s' $(seq 1 200))
run "$LONG" 0
SHOWN=$(sed -n "s/.*ungültiger Tag '\([^']*\)'.*/\1/p" "$T/log" | tail -n1)
no_docker && sig_gone && [ -n "$SHOWN" ] && [ "$(printf '%s' "$SHOWN" | wc -c)" -le 32 ] \
  && ok "überlange Zeile abgelehnt, Log gekürzt" || fail "überlange Zeile abgelehnt, Log gekürzt"

run 'v2.0.1' 1
[ "$(head_tag)" = v2.0.0 ] && sig_gone && grep -q '^v2.0.1 compose up -d --build pistonary$' "$T/calls" \
  && logged 'Build oder Start von v2.0.1 fehlgeschlagen' && logged 'Rollback auf' \
  && ok "fehlgeschlagener Build setzt Repo zurück" || fail "fehlgeschlagener Build setzt Repo zurück"

run 'v2.0.1' 0
[ "$(head_tag)" = v2.0.1 ] && sig_gone && grep -q '^v2.0.1 compose up -d --build pistonary$' "$T/calls" \
  && logged 'Update auf v2.0.1 abgeschlossen' \
  && ok "gültiges Update ausgecheckt und gebaut" || fail "gültiges Update ausgecheckt und gebaut"

# Downgrade (Repo steht jetzt auf v2.0.1)
run 'v2.0.0' 0
no_docker && [ "$(head_tag)" = v2.0.1 ] && sig_gone && logged 'Downgrade' \
  && ok "Downgrade abgelehnt" || fail "Downgrade abgelehnt"

[ "$FAILS" -eq 0 ] && echo "Alle Tests bestanden." || { echo "$FAILS Test(s) fehlgeschlagen"; cat "$T/log"; exit 1; }
