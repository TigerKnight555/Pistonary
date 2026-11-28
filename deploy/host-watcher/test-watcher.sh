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
echo original >"$T/origin/app.txt"
git -C "$T/origin" add app.txt
git -C "$T/origin" -c user.email=t@example.org -c user.name=T commit -q -m eins
git -C "$T/origin" tag v2.0.0
git -C "$T/origin" -c user.email=t@example.org -c user.name=T commit -q --allow-empty -m zwei
git -C "$T/origin" tag v2.0.1
git clone -q "$T/origin" "$T/repo"
git -C "$T/repo" checkout -q v2.0.0

# Docker-Ersatz: protokolliert Aufruf und Version, Exit-Code steuerbar
cat >"$T/docker" <<'EOT'
#!/bin/sh
echo "$PISTONARY_VERSION $*" >>"$DOCKER_CALLS"
# DOCKER_FAIL_FIRST=1: nur der erste Aufruf schlägt fehl
if [ -n "${DOCKER_FAIL_FIRST:-}" ] && [ "$(wc -l <"$DOCKER_CALLS")" -le 1 ]; then exit 1; fi
exit "${DOCKER_EXIT:-0}"
EOT
chmod +x "$T/docker"

# Watcher mit vorbereiteter Signaldatei starten; $1 = Exit-Code des Docker-Ersatzes
# Log und Aufrufliste werden vor jedem Lauf geleert (keine veralteten Treffer)
exec_watcher() {
  : >"$T/log"
  : >"$T/calls"
  PISTONARY_SIGNAL_FILE="$SIG" PISTONARY_REPO_DIR="$T/repo" PISTONARY_WORK_DIR="$T/work" \
    PISTONARY_UPDATE_LOG="$T/log" PISTONARY_DOCKER="$T/docker" DOCKER_CALLS="$T/calls" \
    DOCKER_EXIT="$1" timeout 10 sh "$WATCHER" || true
}
work_clean() { [ -d "$T/work" ] && [ -z "$(ls -A "$T/work")" ]; }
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

# FIFO als Signaldatei: darf nicht hängen, muss entfernt werden
mkfifo "$SIG"
exec_watcher 0
no_docker && sig_gone && work_clean && logged 'keine reguläre Datei' \
  && ok "FIFO als Signaldatei entfernt, kein Hänger" || fail "FIFO als Signaldatei entfernt, kein Hänger"

# Große Datei (5 MB, eine Zeile): schnell abgelehnt, Anfrage entfernt
head -c 5000000 /dev/zero | tr '\0' a >"$SIG"
START=$(date +%s)
exec_watcher 0
ELAPSED=$(( $(date +%s) - START ))
no_docker && sig_gone && work_clean && [ "$ELAPSED" -le 5 ] && logged 'Abgelehnt' \
  && ok "große Datei schnell abgelehnt und entfernt" || fail "große Datei schnell abgelehnt und entfernt"

run 'v2.0.1' 1
[ "$(head_tag)" = v2.0.0 ] && sig_gone && work_clean && grep -q '^v2.0.1 compose up -d --build --wait --wait-timeout 180 pistonary$' "$T/calls" \
  && logged 'Build oder Start von v2.0.1 fehlgeschlagen, Repo zurück auf vorherigen Stand' \
  && ! logged 'Container läuft' && logged 'Rollback auf' \
  && logged 'Vorherige Version v2.0.0 konnte nicht wieder gestartet werden' \
  && ok "fehlgeschlagener Build setzt Repo zurück" || fail "fehlgeschlagener Build setzt Repo zurück"

# Erster Aufruf scheitert, zweiter (Wiederherstellung) klappt
: >"$T/log"; : >"$T/calls"
printf 'v2.0.1\n' >"$SIG"
PISTONARY_SIGNAL_FILE="$SIG" PISTONARY_REPO_DIR="$T/repo" PISTONARY_WORK_DIR="$T/work" \
  PISTONARY_UPDATE_LOG="$T/log" PISTONARY_DOCKER="$T/docker" DOCKER_CALLS="$T/calls" \
  DOCKER_FAIL_FIRST=1 timeout 10 sh "$WATCHER" || true
[ "$(head_tag)" = v2.0.0 ] && sig_gone && [ "$(wc -l <"$T/calls")" -eq 2 ] \
  && [ "$(sed -n 1p "$T/calls")" = 'v2.0.1 compose up -d --build --wait --wait-timeout 180 pistonary' ] \
  && [ "$(sed -n 2p "$T/calls")" = 'v2.0.0 compose up -d --build --wait --wait-timeout 180 pistonary' ] \
  && logged 'Vorherige Version v2.0.0 wieder gestartet' \
  && ok "fehlgeschlagenes Update startet vorherige Version neu" || fail "fehlgeschlagenes Update startet vorherige Version neu"

# Lokale Änderung an einer versionierten Datei: Update wird abgelehnt
echo lokal >"$T/repo/app.txt"
run 'v2.0.1' 0
no_docker && [ "$(head_tag)" = v2.0.0 ] && [ "$(cat "$T/repo/app.txt")" = lokal ] && sig_gone \
  && logged 'Lokale Änderungen an versionierten Dateien' \
  && ok "lokale Änderung verhindert Update" || fail "lokale Änderung verhindert Update"
git -C "$T/repo" checkout -q -- app.txt


# Rollback stellt den vorherigen Branch wieder her
git -C "$T/repo" checkout -q -B work v2.0.0
run 'v2.0.1' 1
[ "$(git -C "$T/repo" symbolic-ref -q --short HEAD || echo none)" = work ] \
  && [ "$(git -C "$T/repo" rev-parse HEAD)" = "$(git -C "$T/repo" rev-parse v2.0.0)" ] \
  && ok "Rollback stellt Branch wieder her" || fail "Rollback stellt Branch wieder her"
git -C "$T/repo" checkout -q v2.0.0

run 'v2.0.1' 0
[ "$(head_tag)" = v2.0.1 ] && sig_gone && grep -q '^v2.0.1 compose up -d --build --wait --wait-timeout 180 pistonary$' "$T/calls" \
  && logged 'Update auf v2.0.1 abgeschlossen' \
  && ok "gültiges Update ausgecheckt und gebaut" || fail "gültiges Update ausgecheckt und gebaut"

# Downgrade (Repo steht jetzt auf v2.0.1)
run 'v2.0.0' 0
no_docker && [ "$(head_tag)" = v2.0.1 ] && sig_gone && logged 'nicht neuer als der aktuelle Stand' \
  && ok "Downgrade abgelehnt" || fail "Downgrade abgelehnt"

# Gleicher Stand wie ausgecheckter Tag: nur neu bauen (Relabel), kein Checkout
run 'v2.0.1' 0
[ "$(wc -l <"$T/calls")" -eq 1 ] && grep -q '^v2.0.1 compose up -d --build --wait --wait-timeout 180 pistonary$' "$T/calls" \
  && [ "$(head_tag)" = v2.0.1 ] && sig_gone && logged 'bereits ausgecheckt, baue nur mit richtiger Versionsnummer neu' \
  && ok "gleicher Stand: nur Neubau mit Tag" || fail "gleicher Stand: nur Neubau mit Tag"

# HEAD auf keinem Tag: zusätzlicher Commit auf v2.0.1, per SHA ausgecheckt
git -C "$T/origin" -c user.email=t@example.org -c user.name=T commit -q --allow-empty -m drei
git -C "$T/repo" fetch -q origin
git -C "$T/repo" checkout -q "$(git -C "$T/origin" rev-parse HEAD)"
EXTRA=$(git -C "$T/repo" rev-parse HEAD)
run 'v2.0.0' 0
no_docker && [ "$(git -C "$T/repo" rev-parse HEAD)" = "$EXTRA" ] && sig_gone && logged 'nicht neuer als der aktuelle Stand' \
  && ok "HEAD ohne Tag: älterer Tag abgelehnt" || fail "HEAD ohne Tag: älterer Tag abgelehnt"
run 'v2.0.1' 0
no_docker && [ "$(git -C "$T/repo" rev-parse HEAD)" = "$EXTRA" ] && sig_gone && logged 'nicht neuer als der aktuelle Stand' \
  && ok "HEAD ohne Tag: Vorfahren-Tag abgelehnt" || fail "HEAD ohne Tag: Vorfahren-Tag abgelehnt"

[ "$FAILS" -eq 0 ] && echo "Alle Tests bestanden." || { echo "$FAILS Test(s) fehlgeschlagen"; cat "$T/log"; exit 1; }
