# Pistonary

Fahrzeugverwaltung für den eigenen Server: Fahrzeuge, Tankbuch, Wartung und Kosten.

Version 2 ist eine Neuentwicklung auf Basis des Prototyps in `prototype/pistonary.html`.
Die alte React/Express-Version liegt unter dem Tag `v1-legacy`.

## Stand

Phase 1 von 10: Anmeldung und Fahrzeugverwaltung. Roadmap und Architektur:
[docs/specs/2026-11-28-remake-architektur.md](docs/specs/2026-11-28-remake-architektur.md).

## Installation mit Docker

```bash
git clone https://github.com/TigerKnight555/Pistonary.git
cd Pistonary
docker compose up -d --build
```

Danach `http://<server>:3001` öffnen und ein Konto registrieren.

Die Daten (SQLite-Datenbank) liegen im Docker-Volume `pistonary-data`.

Daten der alten Version 1 (React/Express) werden noch nicht übernommen; ein Import ist geplant (Phase 9).
Version 1 speichert ihre Datenbank im Container, nicht im `./data`-Ordner. Vor dem Umstieg sichern:

```bash
docker exec pistonary find / -name "*.sqlite" -not -path "*/node_modules/*"
docker cp pistonary:/app/src/database/pistonary.sqlite ./v1-backup.sqlite
```

Den Pfad im zweiten Befehl an die Ausgabe des ersten anpassen.

### Sicherung

Container anhalten, Volume-Inhalt kopieren, Container wieder starten:

```bash
docker compose stop
docker run --rm -v pistonary_pistonary-data:/data -v "$PWD":/backup alpine tar czf /backup/pistonary-backup.tgz -C /data .
docker compose start
```

### Konfiguration

Über Umgebungsvariablen, z. B. in einer `.env` neben `docker-compose.yml`:

| Variable | Standard | Bedeutung |
|---|---|---|
| `PISTONARY_PORT` | `3001` | Port auf dem Host |
| `PISTONARY_ALLOW_SIGNUP` | `true` | Registrierung neuer Konten erlauben. Nach dem Anlegen aller Konten auf `false` setzen. |
| `PISTONARY_SECURE_COOKIES` | `false` | `true`, wenn Pistonary hinter einem HTTPS-Reverse-Proxy läuft |

### Update

```bash
git pull
docker compose up -d --build
```

## Entwicklung

Voraussetzungen: Go 1.26, Node 22.

```bash
# Backend auf :8080
go run ./cmd/pistonary

# Frontend mit Hot Reload auf :5173 (leitet /api an :8080 weiter)
cd web && npm install && npm run dev
```

Tests:

```bash
go test ./...
cd web && npm test
```

## Lizenz

Siehe [LICENSE](LICENSE).
