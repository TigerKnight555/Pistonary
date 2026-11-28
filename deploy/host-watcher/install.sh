#!/bin/sh
# Richtet den Host-Watcher für das Pistonary-Selbst-Update ein (einmalig).
# Aufruf im Repo-Ordner: sudo sh deploy/host-watcher/install.sh
set -eu
[ "$(id -u)" -eq 0 ] || { echo "Bitte mit sudo ausführen." >&2; exit 1; }

HERE=$(cd "$(dirname "$0")" && pwd)
REPO_DIR=$(cd "$HERE/../.." && pwd)
SIGNAL_DIR="$REPO_DIR/host-signal"
WORK_DIR="$REPO_DIR/.host-signal-work"

# PathExists= verträgt weder Leerzeichen noch %; Environment="…" kein Anführungszeichen oder Backslash
case "$REPO_DIR" in
  *[[:space:]%]* | *'"'* | *'\'*) echo "Repo-Pfad enthält Leerzeichen, %, Anführungszeichen oder Backslash: $REPO_DIR – bitte an einen anderen Ort verschieben." >&2; exit 1 ;;
esac

mkdir -p "$SIGNAL_DIR"
chown 10001:10001 "$SIGNAL_DIR" # Container-Benutzer aus dem Dockerfile darf schreiben
chmod 755 "$SIGNAL_DIR"

# Privater Arbeitsordner (nur root), selbes Dateisystem wie der Signal-Ordner
mkdir -p "$WORK_DIR"
chown root:root "$WORK_DIR"
chmod 700 "$WORK_DIR"

install -m 755 "$HERE/pistonary-selfupdate-watcher.sh" /usr/local/bin/pistonary-selfupdate-watcher.sh

cat >/etc/systemd/system/pistonary-selfupdate.path <<EOF
[Unit]
Description=Pistonary: wartet auf eine Update-Anforderung

[Path]
PathExists=$SIGNAL_DIR/selfupdate.request
Unit=pistonary-selfupdate.service

[Install]
WantedBy=multi-user.target
EOF

cat >/etc/systemd/system/pistonary-selfupdate.service <<EOF
[Unit]
Description=Pistonary: Selbst-Update ausführen
After=docker.service
StartLimitIntervalSec=0

[Service]
Type=oneshot
Environment="PISTONARY_SIGNAL_FILE=$SIGNAL_DIR/selfupdate.request"
Environment="PISTONARY_REPO_DIR=$REPO_DIR"
Environment="PISTONARY_WORK_DIR=$WORK_DIR"
ExecStart=/usr/local/bin/pistonary-selfupdate-watcher.sh
TimeoutStartSec=45min
EOF

# Log-Rotation für das Update-Protokoll
cat >/etc/logrotate.d/pistonary-selfupdate <<EOF
/var/log/pistonary-selfupdate.log {
  weekly
  rotate 8
  compress
  missingok
  notifempty
}
EOF

systemctl daemon-reload
systemctl enable --now pistonary-selfupdate.path
systemctl restart pistonary-selfupdate.path # greift Änderungen bei erneutem Aufruf auf
systemctl is-active pistonary-selfupdate.path
echo "Host-Watcher eingerichtet. Signal-Ordner: $SIGNAL_DIR"
echo "Danach Pistonary neu starten: docker compose up -d"
