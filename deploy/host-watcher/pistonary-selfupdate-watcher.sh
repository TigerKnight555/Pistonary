#!/bin/sh
# Pistonary Host-Watcher: aktualisiert Pistonary auf einen Release-Tag.
# Gestartet von systemd (pistonary-selfupdate.path), sobald der Container die
# Signaldatei schreibt. Läuft als root, der Inhalt der Signaldatei ist also
# nicht vertrauenswürdig. Schlägt der Build fehl, läuft der alte Container
# weiter und das Repo wird auf den vorherigen Stand zurückgesetzt.
set -u
SIGNAL_FILE="${PISTONARY_SIGNAL_FILE:?nicht gesetzt – kommt aus dem systemd-Unit}"
REPO_DIR="${PISTONARY_REPO_DIR:?nicht gesetzt – kommt aus dem systemd-Unit}"
LOG="${PISTONARY_UPDATE_LOG:-/var/log/pistonary-selfupdate.log}"
DOCKER="${PISTONARY_DOCKER:-docker}"

log() {
  logger -t pistonary-selfupdate "$*" 2>/dev/null
  echo "$(date '+%F %T') $*" >>"$LOG"
}

[ -e "$SIGNAL_FILE" ] || [ -L "$SIGNAL_FILE" ] || exit 0

# TOCTOU-Schutz: Der Signal-Ordner ist für den Container beschreibbar. Die
# Signaldatei wird deshalb zuerst atomar in einen privaten root-Ordner
# verschoben (mv bewegt einen Symlink selbst, nie sein Ziel); alle Prüfungen
# laufen danach auf der Kopie, die der Container nicht mehr beeinflussen kann.
WORK=$(mktemp -d /run/pistonary-selfupdate.XXXXXX 2>/dev/null) || WORK=$(mktemp -d) || exit 0
trap 'rm -rf "$WORK"' EXIT
chmod 700 "$WORK" 2>/dev/null
if ! mv -f -- "$SIGNAL_FILE" "$WORK/request" 2>/dev/null; then
  log "Signaldatei konnte nicht verschoben werden – abgebrochen"
  exit 0
fi

# Symlink, Verzeichnis o. Ä.: verwerfen (Aufräumen über den trap), nie lesen
if [ -L "$WORK/request" ] || [ ! -f "$WORK/request" ]; then
  log "Signaldatei ist keine reguläre Datei – verworfen"
  exit 0
fi

if [ -z "$(find "$WORK/request" -mmin -10 2>/dev/null)" ]; then
  log "Veraltete Signaldatei verworfen"
  exit 0
fi

# Höchstens 64 Bytes, nur die erste Zeile
RAW=$(head -c 64 "$WORK/request" | head -n1 | tr -d '[:space:]')
TAG="$RAW"

if ! printf '%s' "$TAG" | grep -Eq '^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$'; then
  SAFE=$(printf '%s' "$RAW" | tr -cd 'A-Za-z0-9._-' | cut -c1-32)
  log "Abgelehnt: ungültiger Tag '$SAFE'"
  exit 1
fi

cd "$REPO_DIR" || { log "Repo-Ordner fehlt: $REPO_DIR"; exit 1; }

# git als Besitzer des Repos ausführen (Rechte und Zugangsdaten stimmen dann);
# HOME muss ausdrücklich gesetzt werden, runuser übernimmt es nicht
OWNER=$(stat -c '%U' .git)
OWNER_HOME=$(getent passwd "$OWNER" | cut -d: -f6)
[ -n "$OWNER_HOME" ] || OWNER_HOME=/
as_owner() { runuser -u "$OWNER" -- env HOME="$OWNER_HOME" "$@"; }

if ! as_owner timeout 600 git fetch --tags origin >>"$LOG" 2>&1; then
  log "git fetch fehlgeschlagen"
  exit 1
fi
if ! as_owner git rev-parse -q --verify "refs/tags/$TAG" >/dev/null; then
  log "Abgelehnt: Tag $TAG existiert nicht"
  exit 1
fi

# Kein Downgrade: der Ziel-Tag muss strikt neuer sein als der aktuelle Release-Tag
CUR=$(as_owner git describe --tags --exact-match HEAD 2>/dev/null || true)
if printf '%s' "$CUR" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
  if [ "$TAG" = "$CUR" ] || [ "$(printf '%s\n%s\n' "$CUR" "$TAG" | sort -V | tail -n1)" != "$TAG" ]; then
    log "Abgelehnt: Downgrade oder gleicher Stand ($CUR -> $TAG)"
    exit 1
  fi
fi

PREV=$(as_owner git rev-parse HEAD)
if [ -z "$PREV" ]; then
  log "Aktueller Stand nicht lesbar – abgebrochen"
  exit 1
fi
if ! as_owner git checkout -q -f "refs/tags/$TAG" >>"$LOG" 2>&1; then
  log "git checkout $TAG fehlgeschlagen"
  exit 1
fi
log "Stand $TAG ausgecheckt (vorher $PREV), baue neu"

if PISTONARY_VERSION="$TAG" timeout 1800 $DOCKER compose up -d --build pistonary >>"$LOG" 2>&1; then
  log "Update auf $TAG abgeschlossen"
else
  log "Build oder Start von $TAG fehlgeschlagen – alter Container läuft weiter"
  if as_owner git checkout -q -f "$PREV" >>"$LOG" 2>&1; then
    log "Rollback auf $PREV erfolgreich"
  else
    log "Rollback auf $PREV FEHLGESCHLAGEN – Repo manuell prüfen"
  fi
  exit 1
fi
