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
# Privater Arbeitsordner auf demselben Dateisystem wie der Signal-Ordner, damit
# mv ein atomares rename ist und nie Daten kopiert (kein RAM-/Platzverbrauch)
WORK_BASE="${PISTONARY_WORK_DIR:-$REPO_DIR/.host-signal-work}"

log() {
  logger -t pistonary-selfupdate "$*" 2>/dev/null
  echo "$(date '+%F %T') $*" >>"$LOG"
}

[ -e "$SIGNAL_FILE" ] || [ -L "$SIGNAL_FILE" ] || exit 0

# Schlägt etwas vor oder beim Übernehmen fehl, wird die Anfrage an Ort und Stelle
# gelöscht (rm folgt keinen Symlinks), damit der Path-Unit nicht endlos neu startet
drop_request() {
  log "$1 – Anfrage gelöscht"
  rm -rf -- "$SIGNAL_FILE"
  exit 1
}

# TOCTOU-Schutz: Der Signal-Ordner ist für den Container beschreibbar. Die
# Signaldatei wird deshalb zuerst atomar in einen privaten root-Ordner
# verschoben (mv bewegt einen Symlink selbst, nie sein Ziel); alle Prüfungen
# laufen danach auf der Kopie, die der Container nicht mehr beeinflussen kann.
if [ ! -d "$WORK_BASE" ]; then
  mkdir -p -- "$WORK_BASE" 2>/dev/null || drop_request "Arbeitsordner nicht anlegbar"
  chmod 700 "$WORK_BASE" 2>/dev/null
  [ "$(id -u)" -eq 0 ] && chown root:root "$WORK_BASE" 2>/dev/null
fi
WORK=$(mktemp -d "$WORK_BASE/req.XXXXXX" 2>/dev/null) || drop_request "Arbeitsordner nicht nutzbar"
trap 'rm -rf -- "$WORK"' EXIT
if ! mv -f -- "$SIGNAL_FILE" "$WORK/request" 2>/dev/null; then
  drop_request "Signaldatei konnte nicht verschoben werden"
fi

# Symlink, Verzeichnis, FIFO o. Ä.: verwerfen (Aufräumen über den trap), nie lesen
if [ -L "$WORK/request" ] || [ ! -f "$WORK/request" ]; then
  log "Signaldatei ist keine reguläre Datei – verworfen"
  exit 0
fi

if [ "$(stat -c '%s' "$WORK/request" 2>/dev/null || echo 0)" -gt 1024 ]; then
  log "Abgelehnt: Signaldatei zu groß"
  exit 1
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

# Kein Downgrade: der aktuelle Stand muss ein echter Vorfahre des Ziel-Tags sein
PREV=$(as_owner git rev-parse HEAD)
if [ -z "$PREV" ]; then
  log "Aktueller Stand nicht lesbar – abgebrochen"
  exit 1
fi
TAG_SHA=$(as_owner git rev-parse "refs/tags/$TAG^{commit}" 2>/dev/null)
# Zeigt der Tag auf denselben Commit, wird nur mit der richtigen Versionsnummer
# neu gebaut (Relabel, kein Checkout); sonst muss er ein echter Nachfolger sein
RELABEL=0
if [ -z "$TAG_SHA" ]; then
  log "Abgelehnt: $TAG ist nicht neuer als der aktuelle Stand"
  exit 1
elif [ "$TAG_SHA" = "$PREV" ]; then
  RELABEL=1
elif ! as_owner git merge-base --is-ancestor "$PREV" "refs/tags/$TAG"; then
  log "Abgelehnt: $TAG ist nicht neuer als der aktuelle Stand"
  exit 1
fi

# Bisherige Versionsnummer, falls das Update fehlschlägt und neu gestartet werden muss
OLD=$(as_owner git describe --tags --exact-match "$PREV" 2>/dev/null | head -n1)
[ -n "$OLD" ] || OLD=$(as_owner git rev-parse --short "$PREV" 2>/dev/null)
[ -n "$OLD" ] || OLD=dev

BRANCH=$(as_owner git symbolic-ref -q --short HEAD || true)
if [ "$RELABEL" -eq 1 ]; then
  log "Stand $TAG ist bereits ausgecheckt, baue nur mit richtiger Versionsnummer neu"
else
  if [ -n "$(as_owner git status --porcelain --untracked-files=no 2>/dev/null)" ]; then
    log "Lokale Änderungen an versionierten Dateien – Update abgebrochen (Anpassungen gehören in .env oder docker-compose.override.yml)"
    exit 1
  fi
  if ! as_owner git checkout -q -f "refs/tags/$TAG" >>"$LOG" 2>&1; then
    log "git checkout $TAG fehlgeschlagen"
    exit 1
  fi
  log "Stand $TAG ausgecheckt (vorher $PREV), baue neu"
fi

compose_up() { # $1 = Versionsnummer; wartet bis der Container gesund ist
  PISTONARY_VERSION="$1" timeout 1800 $DOCKER compose up -d --build --wait --wait-timeout 180 pistonary >>"$LOG" 2>&1
}

if compose_up "$TAG"; then
  log "Update auf $TAG abgeschlossen"
else
  log "Build oder Start von $TAG fehlgeschlagen, Repo zurück auf vorherigen Stand"
  ROLLED=1
  if [ "$RELABEL" -eq 0 ]; then
    if as_owner git checkout -q -f "${BRANCH:-$PREV}" >>"$LOG" 2>&1; then
      log "Rollback auf ${BRANCH:-$PREV} erfolgreich"
    else
      log "Rollback auf ${BRANCH:-$PREV} FEHLGESCHLAGEN – Repo manuell prüfen"
      ROLLED=0
    fi
  fi
  if [ "$ROLLED" -eq 1 ] && compose_up "$OLD"; then
    log "Vorherige Version $OLD wieder gestartet"
  else
    log "Vorherige Version $OLD konnte nicht wieder gestartet werden – manuell prüfen"
  fi
  exit 1
fi
