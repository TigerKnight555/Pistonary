# Pistonary Remake – Architektur & Roadmap

Stand: 2026-11-28 · Grundlage: `prototype/pistonary.html` (Ein-Datei-Prototyp, Stand 02.11.2026)

## Ziel

Pistonary wird anhand des Prototyps neu gebaut: gleicher Funktionsumfang und gleiche Bedienung, aber als
wartbare, erweiterbare Anwendung mit echtem Backend für den eigenen Homeserver.

**Anforderungen**

- wartbar und erweiterbar: klare Module je Fachbereich, Fachlogik getestet, Schema-Migrationen
- leichtgewichtig: wenig RAM/CPU im Leerlauf, ein Container, keine externen Dienste
- Datenbank: SQLite (eine Datei, einfach zu sichern)
- mehrere Benutzer, Fahrzeuge teilbar (wie im Prototyp)

## Architektur-Entscheidungen

| # | Entscheidung | Begründung |
|---|---|---|
| 1 | **Backend in Go** (1.26, nur Standardbibliothek + wenige Pakete) | Ein statisches Binary, ~15–25 MB RAM im Leerlauf (Node/Express ~70–100 MB). Gleicher Stack wie MSM, also bekanntes Terrain. |
| 2 | **SQLite über `modernc.org/sqlite`** (reines Go, kein CGO) | Kein C-Compiler im Build, Cross-Compile trivial. WAL-Modus, `foreign_keys=ON`. |
| 3 | **Versionierte SQL-Migrationen** (`internal/storage/migrations/NNNN_name.sql`, per `embed`, Tabelle `schema_migrations`) | Schema wächst mit jeder Phase; jede Änderung nachvollziehbar und automatisch beim Start angewendet. |
| 4 | **Kein ORM**, `database/sql` mit einem Store je Fachpaket | Wenig Magie, SQL lesbar, kein Reflection-Overhead. |
| 5 | **HTTP mit `net/http`-ServeMux** (Go-1.22-Muster `GET /api/cars/{id}`) | Kein Framework nötig. |
| 6 | **Frontend: Svelte 5 + Vite als SPA**, Build per `go:embed` ins Binary | Kleines Bundle, wenig Boilerplate, gleicher Stack wie MSM. Ein Artefakt für Deployment. |
| 7 | **Fachlogik (Verbrauch, Fälligkeit, Kosten) im Go-Backend** | Eine Quelle der Wahrheit; Backend braucht sie ohnehin für Erinnerungen (Discord/iCal). Frontend zeigt nur an. |
| 8 | **Auth: Session-Cookie** (HttpOnly, SameSite=Lax, Token nur als SHA-256 in DB), Passwort per bcrypt | Kein JWT-Handling im Browser, Logout serverseitig wirksam. CSRF-Schutz: schreibende Requests müssen `Content-Type: application/json` haben. |
| 9 | **Geld in Cent (INTEGER), Kilometer als REAL in km, Datum als `YYYY-MM-DD`-TEXT** | Keine Rundungsfehler bei Summen; Meilen-Tachos werden wie im Prototyp exakt in km gespeichert. |
| 10 | **Bilder/Anhänge als Dateien unter `/data/uploads`**, nur Metadaten in SQLite | DB bleibt klein, Backup trotzdem ein Ordner (`/data`). |
| 11 | **Schriften lokal gebündelt** (`@fontsource/*`) statt Google Fonts | Läuft offline im LAN, keine Drittanbieter-Requests. |
| 12 | **Zugriffsprüfung zentral** in `cars.Access(userID, carID)` | Teilen (Phase 8) erweitert `Access` und `List`; alle fahrzeugbezogenen Endpunkte nutzen sie von Anfang an. |
| 13 | **Ein Docker-Container** (Alpine, Non-Root), Volume `/data` | Wie bisher per `docker compose up -d`. |

## Code-Struktur (Ziel)

```
cmd/pistonary/main.go          Start, Config, Wiring
internal/config/               Konfiguration aus Umgebungsvariablen
internal/storage/              SQLite öffnen, Migrationen (migrations/*.sql)
internal/httpx/                JSON-Helfer, Fehlerformat, Middleware
internal/auth/                 Benutzer, Sessions, Login/Registrierung
internal/server/               Router, Frontend-Auslieferung
internal/cars/                 Fahrzeuge, Zugriffsprüfung, später Teilen
internal/fuel/                 Tankungen, Segmente, Verbrauch, Statistik      (Phase 3)
internal/maint/                Wartungsarten, Intervalle, Besuche, Status     (Phase 4)
internal/costs/                Ereignisse, sonstige Kosten, Kostenübersicht   (Phase 6)
internal/...                   je weiterer Fachbereich ein Paket
web/                           Svelte-SPA (src/lib, src/views, src/components)
web/embed.go                   go:embed des Builds
prototype/pistonary.html       Referenz (wird nicht ausgeliefert)
```

Jedes Fachpaket hat dieselbe Form: `store.go` (SQL), `logic.go` (reine Funktionen, falls nötig),
`handler.go` (HTTP), dazu `*_test.go`. Neue Fachbereiche kommen als neues Paket + neue Migration dazu,
ohne bestehende Pakete umzubauen.

## Datenmodell (Ziel, aus dem Prototyp abgeleitet)

| Tabelle | Inhalt (Prototyp-Feld) | Phase |
|---|---|---|
| `users` | Name, E-Mail, Passwort-Hash, Einstellungen als JSON (`settings`) | 1 |
| `sessions` | Token-Hash, User, Ablauf | 1 |
| `cars` | Hersteller, Modell, Baujahr, PS, Kraftstoff, Getriebe, Hubraum, Tachostand beim Kauf, Tacho-Einheit, Kennzeichen, Notizen, Steuer, Versicherung, Kaufdatum, Kaufpreis | 1 |
| `cars` (Erweiterung) | `has_image`, `unrecorded_default`, `use_individual_intervals`, `categories` (JSON), VIN + `vin_data` (JSON), Modell-/Motor-/Farbcode | 2, 4, 7 |
| `attachments` | Art (`car`, `plate`, `visit`, …), Besitzer-ID, Dateiname, Pfad | 2 |
| `refuelings` | Datum, Liter, Preis, km, Teiltankung, Tankung vergessen (`missed`), Sorte, Tankstelle, Notiz | 3 |
| `maintenance_types` | eigene Wartungsarten (Standardarten als Go-Konstanten, wie `MT` im Prototyp) | 4 |
| `car_intervals` | individuelles Intervall je Fahrzeug + Art (km, Monate, aktiv) | 4 |
| `car_unrecorded` | Annahme je Art ohne Eintrag (`purchase`/`due`/`none`) | 4 |
| `visits` | Werkstattbesuch: Datum, km, selbst/Werkstatt, Werkstatt, Arbeitslohn, Rechnung, Notiz | 4 |
| `visit_parts` | Teil: Name, Nummer, Preis | 4 |
| `maintenance` | Position: Art, Datum, km, Kosten, Ort, Besuch, Reifen, Öl, Öl-Liter, Norm, manuelle Fälligkeit (Datum/km), Notiz | 4 |
| `todos` | Vormerkung: Titel, Art, bis, Notiz | 5 |
| `events` | Ereignis: Titel, Typ, Datum, km, Kosten, Beschreibung | 6 |
| `investments` | sonstige Kosten: Datum, Beschreibung, Kategorie, Betrag | 6 |
| `tire_sets` | Reifensatz: Name, Saison, Größe, Marke, DOT, Profil, Lagerort, km vorher | 7 |
| `catalog_parts` | Teilekatalog: Name, Art, OEM-Nr., Alternativen (JSON) | 7 |
| `shopping_items` | Einkaufsliste | 7 |
| `car_equipment` | Ausstattung: Name, Zustand, Notiz | 7 |
| `car_valuations` | Wertgutachten: Datum, Wert, Quelle | 7 |
| `car_shares` | Fahrzeug, Mitbenutzer | 8 |
| `backups` | Backup-Protokoll | 9 |

## Roadmap

Jede Phase ist für sich lauffähig und wird auf dem Homeserver deployt, bevor die nächste beginnt.
Für jede Phase gibt es einen eigenen Detailplan unter `docs/plans/`, geschrieben direkt vor ihrem Start
(damit er auf dem tatsächlichen Code-Stand aufsetzt).

| Phase | Inhalt | Prototyp-Bezug |
|---|---|---|
| **1 Fundament** | Go-Modul, SQLite + Migrationen, Login/Registrierung, Fahrzeuge anlegen/bearbeiten/löschen, Svelte-Grundgerüst mit Navigation, Garage, Docker | `loginView`, `garageView`, `carForm` (Basisfelder) |
| 2 Fahrzeug komplett | Fahrzeugbild (Upload, Verkleinerung), Farben aus Foto, Fixkosten, km/mi-Tacho, Fahrzeug-Tabs | `carView`, `fixedForm`, `extractColors` |
| 3 Tankbuch | Tankungen CRUD, Segmente Volltank-zu-Volltank, Verbrauch, Statistik-Chart (6 Ansichten, Zeiträume), Tankstellen-Vergleich, CSV-Import/-Export | `refDlg`, `segments`, `chartCard`, `stationCard`, `parseCsv` |
| 4 Wartung | Standard- und eigene Wartungsarten, Intervalle je Fahrzeug, Werkstattbesuche mit Positionen und Teilen, Status/Fälligkeit inkl. O-bis-O-Reifenregel und „Wartungen ohne Eintrag" | `MT`, `mstatus`, `visitDlg`, `intervalsView`, `maintView` |
| 5 Dashboard | Hero mit Kilometerzähler, „Als Nächstes fällig", Vormerkungen, Status- und Kosten-Widget, letzte Tankungen | `dashView`, `nextCard`, `todoCard` |
| 6 Kosten | Ereignisse, sonstige Kosten, Kostenübersicht je Zeitraum, Jahresübersicht | `eventTable`, `invTable`, `costs`, `yearCard` |
| 7 Garage-Extras | Reifensätze (DOT-Alter, Profil), Teilekatalog, Einkaufsliste, Ausstattung, Fahrzeugwert, Anhänge, FIN-Abfrage über NHTSA (serverseitig) | `tiresView`, `partsView`, `shopCard`, `equipView`, `valueView`, `nhtsaFetch` |
| 8 Teilen | Fahrzeug mit anderen Benutzern teilen, Freigabe entfernen/verlassen | `shareView` |
| 9 Daten & Backup | **v1-Import** (siehe unten), JSON-Export/-Import (inkl. Import eines Prototyp-Exports), nächtliches SQLite-Backup (`VACUUM INTO`, Aufbewahrung), Wiederherstellen | `exportJson`, `backupCard` |
| 10 Komfort | Einstellungen (Theme, Farben, Einheiten, Statistik-Optionen, Erinnerungsschwellen, Passwort ändern), Discord-Erinnerungen, iCal-Feed, PWA/Offline, Rückgängig beim Löschen | `settingsView`, `notifyCard`, `appCard` |

Nicht übernommen: Demo-Daten-Generator und „Alles löschen" (nur Prototyp), clientseitiges Passwort-Hashing.

## v1-Import (Phase 9)

Die Daten der alten React/Express-Version (SQLite-Datei von TypeORM) werden einmalig übernommen.
Phase 9 ist der früheste sinnvolle Zeitpunkt, weil dann alle Zieltabellen existieren (Phasen 2–6).

**Ablauf:** Kommandozeilen-Befehl im Container, kein Web-Upload (einmalige Aktion, Admin-Sache):

```
docker compose run --rm -v /pfad/zur/v1/pistonary.sqlite:/import/v1.sqlite:ro pistonary import-v1 /import/v1.sqlite [--dry-run]
```

- Liest die v1-Datei nur lesend, schreibt alles in **einer Transaktion** (alles oder nichts).
- `--dry-run` zeigt nur, was übernommen würde (Anzahl je Tabelle, Warnungen), ohne zu schreiben.
- Vorher automatisch ein Backup der v2-Datenbank (`VACUUM INTO`).
- Benutzer werden über die E-Mail zugeordnet. Existiert die E-Mail in v2 schon, bricht der Import für
  diesen Benutzer ab (keine Doppelungen); ein zweiter Lauf ist damit gefahrlos.
- Am Ende ein Bericht: übernommen / übersprungen / Warnungen.

**Zuordnung**

| v1 | v2 | Hinweise |
|---|---|---|
| `users` (email, name, password) | `users` | bcrypt-Hash (`$2b$`) wird 1:1 übernommen, **altes Passwort bleibt gültig**. `selectedCarId` → Einstellung „gewähltes Fahrzeug" |
| `car` | `cars` | `licensePlate`→`plate`, `power` (PS)→`power_ps`, `powerUnit`, `engineSize`→`engine_ccm`, `mileage`+`mileageUnit` (`miles`/`mi`→`mi`)→`mileage_km`/`odo_unit`, `taxCosts`/`insuranceCosts` (€)→Cent, `useIndividualIntervals` |
| `car.image` (Base64) | Fahrzeugbild-Datei | dekodieren, wie ein Upload verkleinern |
| `car.additionalInfo` (JSON: vin, color) | `vin`, Farbe | nur falls befüllt (in v1 ohne Oberfläche) |
| `refueling` | `refuelings` | `amount`→Liter, `price` (€)→Cent, `isPartialRefueling`→Teiltankung, `notes` |
| `maintenance` | `maintenance` (+ je ein `visits`-Eintrag) | `type` 1:1 (gleiche 22 Schlüssel; Altschlüssel `engine_oil`/`oil_filter`→`oil_change`), `lastPerformed`→Datum, `lastMileage`→km, `cost`→Cent, Reifentyp aus dem Namen („Reifenwechsel auf Winterreifen"). `nextDue`/`intervalMonths` usw. werden **nicht** übernommen, v2 rechnet selbst |
| `maintenance_types` (`is_standard = 0`) | eigene Wartungsarten | Standardarten nicht übernehmen (in v2 fest eingebaut) |
| `car_maintenance_intervals` | `car_intervals` | `is_active` → aktiv/deaktiviert, Typ über `maintenance_types.name` zuordnen |
| `investments` | `investments` | `amount` (€)→Cent, Kategorie, Notizen |
| `car_event` | `events` | Typ-Schlüssel sind gleich bzw. Teilmenge, `cost`→Cent |
| `piston` | – | nicht übernommen (Altlast ohne Bezug zu Autos) |

**Nicht übernehmbar** (lag in v1 nur im Browser-`localStorage`): Farben, Dunkelmodus, Statistik-Optionen
und die ausgewählten Wartungskategorien je Fahrzeug. Letztere ergibt v2 aus den vorhandenen Einträgen
(Arten mit Eintrag sind immer aktiv) plus den Standardkategorien.

**Datumswerte:** v1 speichert `datetime` als Text (z. B. `2025-09-16 00:00:00.000`, vermutlich UTC).
Umrechnung nach `Europe/Berlin`, dann nur das Datum. Testfall: 22:00/23:00 Uhr am Vortag muss auf den
richtigen Kalendertag fallen.

**Testdaten:** Die im alten Repo eingecheckte Entwicklungsdatenbank (`v1-legacy:src/database/pistonary.sqlite`)
dient als Prüfdatei für den Importer. Sie wird nicht in v2 eingecheckt (`*.sqlite` in `.gitignore`);
Tests nutzen eine selbst erzeugte, anonymisierte Fixture mit demselben Schema.

**Vor dem Umstieg auf dem Homeserver:** v1 hat die Datenbank im Container unter `src/database/` abgelegt,
nicht im gemounteten `./data`-Ordner. Die Datei muss gesichert werden, **bevor** der v1-Container
neu gebaut oder entfernt wird (`docker cp pistonary:/app/src/database/pistonary.sqlite ./v1-backup.sqlite`,
genauen Pfad vorher mit `docker exec pistonary find / -name "*.sqlite"` prüfen).

## Ressourcen-Ziel

- Container-Image < 30 MB
- RAM im Leerlauf < 40 MB, CPU im Leerlauf ~0 %
- `mem_limit: 128m` in Compose als Schutzgrenze

## Verbindliche Regeln für Phase 2–10

1. Migrationen fügen nur Spalten (`ADD COLUMN`) oder neue Tabellen hinzu. Tabellen-Rebuilds nur mit der ersten Zeile `-- pistonary:foreign-keys-off`.
2. Store-Code prüft `cars.Access`, bevor eine Transaktion geöffnet wird, und nutzt `*sql.DB` nie innerhalb einer Transaktion oder während über Zeilen iteriert wird (eine Verbindung, sonst Deadlock).
3. Jedes neue schreibgeschützte `Car`-Feld braucht einen Round-Trip-Test im Frontend (`toInput`-Whitelist).
4. Migrationsnummern müssen branchübergreifend eindeutig sein; der Runner verweigert Duplikate.

## Git

Gitflow wie bei MSM: `feature/*` von `develop`, Release über `release/*` nach `main` mit Semver-Tag.
Das Remake läuft auf `feature/remake`. Die alte React/Express-App bleibt in der Historie von `main`
erhalten und bekommt vor dem Entfernen den Tag `v1-legacy`. Das Remake startet als `v2.0.0`.
