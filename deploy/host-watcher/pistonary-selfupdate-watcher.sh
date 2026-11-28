#!/bin/sh
# Pistonary Host-Watcher: aktualisiert Pistonary auf einen Release-Tag.
# Gestartet von systemd (pistonary-selfupdate.path), sobald der Container die
# Signaldatei schreibt. Schlägt der Build fehl, läuft der alte Container weiter
# und das Repo wird auf den vorherigen Stand zurückgesetzt.
set -u
SIGNAL_FILE="${PISTONARY_SIGNAL_FILE:?nicht gesetzt – kommt aus dem systemd-Unit}"
REPO_DIR="${PISTONARY_REPO_DIR:?nicht gesetzt – kommt aus dem systemd-Unit}"
LOG="${PISTONARY_UPDATE_LOG:-/var/log/pistonary-selfupdate.log}"
DOCKER="${PISTONARY_DOCKER:-docker}"

log() {
  logger -t pistonary-selfupdate "$*" 2>/dev/null
  echo "$(date '+%F %T') $*" >>"$LOG"
}

[ -f "$SIGNAL_FILE" ] || exit 0

if [ -z "$(find "$SIGNAL_FILE" -mmin -10 2>/dev/null)" ]; then
  rm -f "$SIGNAL_FILE"
  log "Veraltete Signaldatei verworfen"
  exit 0
fi

TAG=$(head -n1 "$SIGNAL_FILE" | tr -d '[:space:]')
rm -f "$SIGNAL_FILE"

if ! printf '%s' "$TAG" | grep -Eq '^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$'; then
  log "Abgelehnt: ungültiger Tag '$TAG'"
  exit 1
fi

cd "$REPO_DIR" || { log "Repo-Ordner fehlt: $REPO_DIR"; exit 1; }

# git als Besitzer des Repos ausführen (Rechte und Zugangsdaten stimmen dann)
OWNER=$(stat -c '%U' .git)
as_owner() { runuser -u "$OWNER" -- "$@"; }

if ! as_owner timeout 600 git fetch --tags origin >>"$LOG" 2>&1; then
  log "git fetch fehlgeschlagen"
  exit 1
fi
if ! as_owner git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then
  log "Abgelehnt: Tag $TAG existiert nicht"
  exit 1
fi

PREV=$(as_owner git rev-parse HEAD)
if ! as_owner git checkout -q -f "$TAG" >>"$LOG" 2>&1; then
  log "git checkout $TAG fehlgeschlagen"
  exit 1
fi
log "Stand $TAG ausgecheckt (vorher $PREV), baue neu"

if PISTONARY_VERSION="$TAG" timeout 1800 $DOCKER compose up -d --build pistonary >>"$LOG" 2>&1; then
  log "Update auf $TAG abgeschlossen"
else
  log "Build oder Start von $TAG fehlgeschlagen – alter Container läuft weiter, Repo zurück auf $PREV"
  as_owner git checkout -q -f "$PREV" >>"$LOG" 2>&1
  exit 1
fi
