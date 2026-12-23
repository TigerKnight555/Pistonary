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

## Datenbank-Grundsätze

Die v1-Datenbank hatte strukturelle Fehler, die v2 vermeidet:

| v1-Problem | v2-Regel |
|---|---|
| Abgeleitete Werte gespeichert (`nextDue`, `nextMileageDue`, Intervall-Kopien in jeder Wartung, `averageConsumption`, `totalCost`) – veralten sofort | **Eine Quelle der Wahrheit:** nichts speichern, was sich berechnen lässt (Fälligkeit, Verbrauch, Kosten, aktueller km-Stand). Berechnung in Go. |
| Geld als `REAL`/`decimal`, Datum als `datetime` mit Zeitzonen-Unschärfe | **Feste Einheiten:** Geld `INTEGER` in Cent, Strecke `REAL` in km, Menge `REAL` in Litern, Kalenderdatum `TEXT` `YYYY-MM-DD`, Zeitpunkte `TEXT` UTC (`datetime('now')`). Spaltennamen tragen die Einheit (`_cents`, `_km`). |
| Gemischte Namen (`licensePlate`, `car_id`, `createdAt`, `created_at`) | **Einheitlich `snake_case`**, Tabellen im Plural, `id INTEGER PRIMARY KEY`, `created_at` überall. |
| Keine erzwungenen Fremdschlüssel, Waisen beim Löschen | **Fremdschlüssel überall**, `ON DELETE CASCADE` vom Fahrzeug abwärts, Index auf jeder FK-Spalte, `foreign_keys=ON`. |
| Wartungsarten an fünf Stellen (Konstanten, DB-Tabelle, Context-Fallback, JSON am Auto, Namens-Mapping), Zuordnung über Namen | **Eine Tabelle `maintenance_types`** mit stabilem Schlüssel; Standardarten per Migration angelegt, eigene Arten mit `user_id`. Verweise immer per FK, nie per Name. |
| Zwei Flags für eine Sache (`useStandardIntervals` + `useIndividualIntervals`) | Jede Information genau einmal; Abweichung vom Standard = gesetzter Wert, Standard = `NULL`. |
| Listen und Beziehungen als JSON (`maintenanceCategories`, `additionalInfo`) | **JSON nur für unstrukturierte Fremddaten** (`vin_data` = NHTSA-Antwort) und Benutzereinstellungen (`users.settings`, in Go als Struct mit Defaults validiert). Alles, wonach gefiltert oder worauf verwiesen wird, bekommt Spalten oder Tabellen. |
| Bilder als Base64 in der Fahrzeug-Zeile | **Dateien auf Platte**, in der DB nur Metadaten. |
| Daten im Browser (`localStorage`: Wartungskategorien, Einstellungen) | **Alles Benutzerbezogene auf dem Server.** |
| Schema per `synchronize`, keine Migrationen | **Schema nur über nummerierte Migrationen** (siehe Regeln unten). |
| Fremdes Altlast-Schema (`piston`) | Nur Tabellen, die zur Fachlichkeit gehören. |
| — | **Keine polymorphen Verweise** (`owner_kind` + `owner_id` ohne FK); stattdessen echte FK-Spalten. |
| Aufzählungen frei als Text | Feste Werte (Einheiten, Saison, Modus) mit `CHECK`; fachliche Listen (Kraftstoff, Getriebe) zusätzlich in Go validiert. |

## Datenmodell (Ziel, aus dem Prototyp abgeleitet)

| Tabelle | Inhalt | Phase |
|---|---|---|
| `users` | Name, E-Mail, Passwort-Hash, `settings` (JSON, siehe Grundsätze) | 1 |
| `users` (Erweiterung) | `is_admin` (erster registrierter Benutzer, darf System-Einstellungen und Updates) | 1b |
| `users` (Erweiterung) | `must_change_password` (vom Admin gesetztes Passwort) | 10 |
| `sessions` | Token-Hash, User, Ablauf | 1 |
| `cars` | Hersteller, Modell, Baujahr, PS, Leistungseinheit, Kraftstoff, Getriebe, Hubraum, Tachostand beim Kauf, Tacho-Einheit, Kennzeichen, Notizen, Steuer, Versicherung, Kaufdatum, Kaufpreis | 1 |
| `cars` (Erweiterung) | `unrecorded_default` (`purchase`/`due`/`none`), VIN, `vin_data` (JSON), Modell-/Motor-/Farbcode, Farbname, Katalog-Link | 2, 4, 7 |
| `attachments` | Datei-Metadaten: `car_id` (FK, Pflicht), `visit_id` (FK, optional), Art (`car_image`/`plate`/`invoice`/`photo`), Dateiname, Typ, Größe; Datei unter `/data/uploads` | 2 |
| `refuelings` | Datum, Liter, Preis (Cent), km, Teiltankung, vorherige Tankung fehlt (`missed`), Sorte, Tankstelle, Notiz | 3 |
| `maintenance_types` | `key`, Bezeichnung, Gruppe, Standard-Intervall (km, Monate), `user_id` (`NULL` = Standardart), Reihenfolge. Die 22 Standardarten kommen per Migration. | 4 |
| `car_maintenance_settings` | je Fahrzeug + Art (PK beides): überwacht ja/nein (`NULL` = Standardauswahl), `interval_custom` (nur dann gelten die km/Monate der Zeile; `NULL` = kein solches Intervall), deaktiviert, Annahme ohne Eintrag (`NULL` = Fahrzeug-Standard). Ersetzt v1-`car_maintenance_intervals`, `maintenanceCategories` und `localStorage` | 4 |
| `visits` | Wartungstermin: Datum, km, selbst/Werkstatt, Werkstatt, Arbeitslohn (Cent), Rechnungsnr., Notiz. Jede Wartung gehört zu genau einem Termin. | 4 |
| `visit_items` | Position eines Termins: `type_id` (FK), Kosten (Cent), Reifensaison (nur Reifenwechsel; `tire_set_id` folgt mit Phase 7), Titel (nur „Sonstiges“), Öl-Spezifikation/Menge/Norm (nur Ölwechsel), manuelle Fälligkeit (Datum/km), Notiz | 4 |
| `visit_parts` | verbautes Teil: Name, Nummer, Preis (Cent) | 4 |
| `todos` | Vormerkung: Titel, `type_id` (optional), bis, Notiz | 5 |
| `events` | Ereignis: Titel, Typ, Datum, km, Kosten (Cent), Beschreibung, Notiz | 6 |
| `expenses` | sonstige Kosten: Datum, Beschreibung, Kategorie, Betrag (Cent), Notiz | 6 |
| `tire_sets` | Reifensatz: Name, Saison, Größe, Marke, DOT, Profil + Messdatum, Lagerort, km vor Erfassung | 7 |
| `catalog_parts` + `catalog_part_numbers` | Teilekatalog: Name, `type_id`, OEM-Nr.; Alternativnummern als eigene Zeilen (Marke, Nummer) | 7 |
| `shopping_items` | Einkaufsliste: Name, Nummer, erledigt, `type_id` (optional) | 7 |
| `car_equipment` | Ausstattung: Name, Zustand (`original`/`retrofit`/`removed`), Notiz | 7 |
| `car_valuations` | Wertgutachten: Datum, Wert (Cent), Quelle | 7 |
| `car_shares` | Fahrzeug, Mitbenutzer | 8 |
| `app_settings` | Schlüssel/Wert: Einstellungen und letzter Stand der Sicherung (Typen prüft Go) | 9 |

Gegenüber dem Prototyp zusammengeführt: `car_intervals`, `car_unrecorded` und `cars.categories` (JSON)
→ `car_maintenance_settings`; Standard-Wartungsarten als Konstanten → Zeilen in `maintenance_types`;
Alternativnummern (JSON) → `catalog_part_numbers`; „investments" heißt fachlich richtig `expenses`.

## Roadmap

Jede Phase ist für sich lauffähig und wird auf dem Homeserver deployt, bevor die nächste beginnt.
Für jede Phase gibt es einen eigenen Detailplan unter `docs/plans/`, geschrieben direkt vor ihrem Start
(damit er auf dem tatsächlichen Code-Stand aufsetzt).

| Phase | Inhalt | Prototyp-Bezug |
|---|---|---|
| **1 Fundament** | Go-Modul, SQLite + Migrationen, Login/Registrierung, Fahrzeuge anlegen/bearbeiten/löschen, Svelte-Grundgerüst mit Navigation, Garage, Docker | `loginView`, `garageView`, `carForm` (Basisfelder) |
| **1b Selbst-Update** | Admin-Rolle, Versionsanzeige, Release-Check über GitHub, Update per Knopfdruck über Host-Watcher (siehe unten), Release-Prozess mit Semver-Tags | – (wie MSM) |
| 2 Fahrzeug komplett | Fahrzeugbild (Upload, Verkleinerung), Fixkosten, km/mi-Tacho, Fahrzeug-Tabs | `carView`, `fixedForm` |
| 3 Tankbuch | Tankungen CRUD, Segmente Volltank-zu-Volltank, Verbrauch, Statistik-Chart (6 Ansichten, Zeiträume), Tankstellen-Vergleich, CSV-Import/-Export | `refDlg`, `segments`, `chartCard`, `stationCard`, `parseCsv` |
| 4 Wartung | Standard- und eigene Wartungsarten, Intervalle je Fahrzeug, Werkstattbesuche mit Positionen und Teilen, Status/Fälligkeit inkl. O-bis-O-Reifenregel und „Wartungen ohne Eintrag" | `MT`, `mstatus`, `visitDlg`, `intervalsView`, `maintView` |
| 5 Dashboard | Hero mit Kilometerzähler, „Als Nächstes fällig", Vormerkungen, Status- und Kosten-Widget, letzte Tankungen | `dashView`, `nextCard`, `todoCard` |
| 6 Kosten | Ereignisse, sonstige Kosten, Kostenübersicht je Zeitraum, Jahresübersicht | `eventTable`, `invTable`, `costs`, `yearCard` |
| 7 Garage-Extras | Reifensätze (DOT-Alter, Profil), Teilekatalog, Einkaufsliste, Ausstattung, Fahrzeugwert, Anhänge, FIN-Abfrage über NHTSA (serverseitig) | `tiresView`, `partsView`, `shopCard`, `equipView`, `valueView`, `nhtsaFetch` |
| 8 Teilen (erledigt) | Fahrzeug mit anderen Benutzern teilen, Freigabe entfernen/verlassen | `shareView` |
| 9 Daten & Backup | **v1-Import** (siehe unten), JSON-Export der eigenen Daten (siehe unten), nächtliche Sicherung von Datenbank und Bildern (`VACUUM INTO`, Zip, Aufbewahrung), Wiederherstellen | `exportJson`, `backupCard` |
| 10 Komfort | Einstellungen (Theme, Farben inkl. Farben aus dem Fahrzeugfoto, aus Phase 2 verschoben; Einheiten, Statistik-Optionen, Erinnerungsschwellen, Passwort ändern), Benutzerverwaltung (Admins ernennen, Registrierung freigeben), Discord-Erinnerungen, iCal-Feed, PWA/Offline, Rückgängig beim Löschen | `settingsView`, `notifyCard`, `appCard`, `extractColors` |

Nicht übernommen: Demo-Daten-Generator und „Alles löschen" (nur Prototyp), clientseitiges Passwort-Hashing.

## Teilen (Phase 8)

`car_shares(car_id, user_id)` (Migration 0015); Besitzer bleibt `cars.owner_id`. Es gibt genau eine Art
Mitbenutzer. `cars.Access` liefert `RoleOwner` oder `RoleShared`, Fremde und Entfernte bekommen „nicht gefunden“;
`cars.List` filtert passend dazu. Entzogener Zugriff wirkt ab der nächsten Anfrage.

| Nur Besitzer (Mitbenutzer: 403) | Besitzer und Mitbenutzer |
|---|---|
| Stammdaten (auch „Wartungen ohne Eintrag“), Fahrzeug löschen, Fahrzeugbild, FIN-Abfrage, Typenschild-Fotos anlegen und löschen, Freigaben sehen, anlegen, andere entfernen | alles lesen; Tankungen (auch CSV-Import), Termine samt Belegen, Vormerkungen, Ereignisse, sonstige Kosten, Reifen, Ausstattung, Wert, Teile, Einkaufsliste, Wartungseinstellungen; selbst verlassen |

`internal/server/share_test.go` prüft jede Route mit Fahrzeugbezug für Besitzer, Mitbenutzer, Fremde und
Ex-Mitbenutzer und schlägt fehl, wenn eine neue Route in der Tabelle fehlt.

**Freigaben:** `GET|POST /api/cars/{id}/shares`, `DELETE /api/cars/{id}/shares/{userId}`. Geteilt wird über die
E-Mail eines registrierten Kontos, höchstens 20 je Fahrzeug, höchstens 10 Versuche je Benutzer in 15 Minuten
(die Antwort verrät, ob es das Konto gibt). E-Mail-Adressen sieht nur der Besitzer. Das Fahrzeug-JSON nennt
`role`, `ownerName` und für den Besitzer `sharedCount`.

**Eigene Wartungsarten** gehören weiter einem Benutzer; alle Regeln stehen in `internal/cars/types.go`:

- An einem Fahrzeug sichtbar und wählbar (`GET /api/cars/{id}/maintenance/types`, Übersicht und Prüfung aller
  Eingaben) sind die Standardarten, die eigenen und alle dort verwendeten oder überwachten Arten. Andere private
  Arten bleiben unsichtbar.
- Ändern und löschen kann eine Art nur, wer sie angelegt hat. Löschen geht nicht, solange sie in Terminen steht,
  an einem fremden Fahrzeug zugeordnet oder überwacht ist oder in Vormerkungen, Teilen bzw. der Einkaufsliste
  eines geteilten Fahrzeugs steht.
- Endet ein Zugriff (entfernt, verlassen, Konto gelöscht), bekommt der Besitzer für das Verwendete eine eigene
  Art (gleiche wird wiederverwendet, sonst „Name (2)“) und die Einträge zeigen darauf.

**Sammelstellen:** Dashboard, Kosten, Kalender und Discord umfassen geteilte Fahrzeuge, jeweils mit den
Schwellen des Empfängers. Der Export enthält nur eigene Fahrzeuge (samt Einträgen der Mitbenutzer).
Rückgängig setzt den Zugriff zum Zeitpunkt des Zurückholens voraus. Wird der Besitzer gelöscht, verschwindet das
Fahrzeug auch für Mitbenutzer (die Rückfrage nennt die Zahl der Personen); wird ein Mitbenutzer gelöscht, nur
seine Freigabe. Offline gespeicherte Stände nicht mehr sichtbarer Fahrzeuge entfallen beim nächsten Laden der
Fahrzeugliste, wartende Tankungen bleiben mit Fehlermeldung stehen. Eine Wiederherstellung bringt auch die
Freigaben des gesicherten Stands zurück.

## Teile, Einkaufsliste und Anhänge (Phase 7)

- `attachments`: `invoice` und `photo` gehören immer zu einem Termin (höchstens 10), `plate` zum Fahrzeug
  (höchstens 5). Wird ein Termin gelöscht, verschwinden Zeilen und Dateien mit ihm. Löscht ihn eine ältere
  Programmversion (`ON DELETE SET NULL`), räumt der Start die Belege ohne Termin weg.
- Uploads nur über `POST /api/visits/{id}/attachments` und `POST /api/cars/{id}/plates` (roher Bildkörper);
  nur diese und das Fahrzeugbild sind von der JSON-Pflicht (CSRF) ausgenommen.
- Einkaufsliste: Beim Speichern eines Termins werden neu eingetragene Teile abgehakt (Teilenummer, sonst
  Bezeichnung).

## Sicherung und Export (Phase 9)

- Format: Zip mit `manifest.json` (Format 1, Version, Schema, Prüfsummen), `pistonary.db` (ohne Sitzungen)
  und `uploads/<hex>.jpg`. Code in `internal/backup`, Bedienung siehe README.
- Wiederherstellen: prüfen, bestätigen, `pre-restore-*.zip`, Neustart; eingespielt wird vor dem Öffnen der
  Datenbank durch Umbenennen mit Fortschrittsmarker, sodass nach jedem Abbruch der alte oder der neue Stand
  vollständig ist. Der Marker für den Rückweg liegt vorbereitet bereit (Umbenennen klappt auch auf voller
  Platte); liegt ein vollständiger Stand am Platz, verhindert kein Fehler mehr den Start. `backup.*` in
  `app_settings` gehört zur Installation und übersteht die Wiederherstellung.
- Der Marker trägt Zeitpunkt und Fingerprint der ersetzten Datenbank; passt eines nicht mehr, verfällt er.
  Zwischen Sicherheitskopie und Neustart antworten schreibende Anfragen mit 503 (`backup.Guard`).
- Sperre `/data/pistonary.lock` (flock bzw. `LockFileEx`): Server, `backup` und `import-v1` halten sie geteilt,
  das Einspielen braucht sie exklusiv. Neue Befehle, die die Datenbank öffnen, rufen `backup.Share` auf.
- Geprüft wird der Aufbau der Datenbank gegen eine frische auf demselben Migrationsstand
  (`storage.SchemaAt`). Darum dürfen veröffentlichte Migrationen nicht mehr geändert werden (Kommentare und
  Leerraum zählen nicht).
- Aufbewahrung löscht nur selbst angelegte Dateien (Liste in `app_settings`), nie die eben angelegte, und nur,
  wenn die neue Sicherung die Prüfung der Wiederherstellung besteht.
- `GET /api/export` liefert jedem Benutzer seine Daten als JSON. **Es gibt bewusst keinen JSON-Import**
  (auch nicht für Prototyp-Exporte): Zurückholen übernimmt die Sicherung.

## v1-Import (ab Phase 1c, wächst pro Phase)

Die Daten der alten React/Express-Version (SQLite-Datei von TypeORM) werden **inkrementell** übernommen:
Der Import (`internal/importv1`) übernimmt, was v2 schon speichern kann, und merkt sich in der Tabelle
`import_map (source, kind, old_id, new_id)` die Zuordnung alt→neu. Der Admin führt ihn nach jedem Release
einfach erneut aus; bereits übernommene Datensätze werden übersprungen (keine Doppelungen).
Phase 1c übernimmt Benutzer und Fahrzeuge, jede spätere Phase ergänzt ihre Daten (siehe Regel 8).

**Ablauf:** Kommandozeilen-Befehl im Container, kein Web-Upload (Admin-Sache):

```
docker compose run --rm --no-deps -v ~/pistonary-v1-backup.sqlite:/import/v1.sqlite:ro pistonary import-v1 [--dry-run] /import/v1.sqlite
```

- Liest die v1-Datei nur lesend, schreibt alles in **einer Transaktion** (alles oder nichts).
- `--dry-run` zeigt nur, was übernommen würde (Anzahl je Tabelle, Warnungen), ohne zu schreiben.
- Vorher automatisch ein Backup der v2-Datenbank (`VACUUM INTO` nach `backups/pre-import-v1-*.db`).
- Benutzer werden über die E-Mail (kleingeschrieben, getrimmt) zugeordnet. Existiert sie in v2 schon, wird
  das Konto **verknüpft** (Fahrzeuge landen dort, Passwort bleibt); sonst wird es mit dem v1-Hash angelegt.
- Am Ende ein Bericht: übernommen / übersprungen / Warnungen.

**Zuordnung**

| v1 | v2 | Hinweise |
|---|---|---|
| `users` (email, name, password) | `users` | bcrypt-Hash (`$2b$`) wird 1:1 übernommen, **altes Passwort bleibt gültig**. `selectedCarId` → Einstellung „gewähltes Fahrzeug" |
| `car` | `cars` | `licensePlate`→`plate`, `power` (PS)→`power_ps`, `powerUnit`, `engineSize`→`engine_ccm`, `mileage`+`mileageUnit` (`miles`/`mi`→`mi`)→`mileage_km`/`odo_unit`, `taxCosts`/`insuranceCosts` (€)→Cent, `useIndividualIntervals` |
| `car.image` (Base64) | Fahrzeugbild-Datei + `attachments` | dekodieren, wie ein Upload verkleinern (nur JPEG/PNG, sonst Warnung); in v2 gesetzte oder gelöschte Bilder bleiben unangetastet (`import_map` kind `car_image`) |
| `car.additionalInfo` (JSON: vin, color) | `vin`, `color_name` | nur in leere Felder, auch bei schon übernommenen Fahrzeugen, je Fahrzeug einmal (`import_map` kind `car_info`); Unlesbares wird ignoriert |
| `refueling` | `refuelings` | `amount`→Liter, `price` (€)→Cent, `isPartialRefueling`→Teiltankung, `notes` |
| `maintenance` | `visits` + `visit_items` (je Eintrag ein Termin mit einer Position) | `type` 1:1 (gleiche 22 Schlüssel; Altschlüssel `engine_oil`/`oil_filter`→`oil_change`), `lastPerformed`→Datum, `lastMileage`→km, `cost`→Cent, Reifentyp aus dem Namen („Reifenwechsel auf Winterreifen"). `nextDue`/`intervalMonths` usw. werden **nicht** übernommen, v2 rechnet selbst |
| `maintenance_types` (`is_standard = 0`) | `maintenance_types` mit `user_id` | Standardarten nicht übernehmen (in v2 per Migration vorhanden), v1-Standardarten über ihren Namen auf die v2-Schlüssel abbilden |
| `car_maintenance_intervals` | `car_maintenance_settings` | `is_active` → aktiv/deaktiviert, gesetzte Intervalle → `interval_custom`, Typ über `maintenance_types.name` zuordnen (auch ohne Klammerzusatz); vorhandene v2-Einstellungen bleiben |
| `investments` | `expenses` | `amount` (€)→Cent, `date` wie Tankungen (Europe/Berlin), Beschreibung, Kategorie, Notizen |
| `car_event` | `events` | Typ-Schlüssel sind Teilmenge von v2 (unbekannte → `other` mit Warnung), reines Datum ohne Umrechnung, `cost`→Cent, `mileage`→km, Beschreibung, Notizen |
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

## Selbst-Update (Phase 1b)

Pistonary aktualisiert sich auf Knopfdruck selbst, nach dem in MSM bewährten Muster
(MSM-Entscheidung #15, `internal/selfupdate` + `deploy/host-watcher`). Direkt nach Phase 1, damit alle
weiteren Phasen schon per Knopf auf den Homeserver kommen.

**Ablauf**

1. **Versionsanzeige:** Die laufende Version wird beim Docker-Build per `-ldflags -X main.version=<tag>`
   eingebaut (Compose-Build-Argument `VERSION: ${PISTONARY_VERSION:-dev}`). `GET /api/system/version` liefert sie.
2. **Release-Check:** Der Server fragt alle 6 Stunden (und auf Knopfdruck) die GitHub-API
   `repos/TigerKnight555/Pistonary/releases` ab. Nur Semver-Tags `vX.Y.Z` zählen; der Tag `v1-legacy`
   und alles unter v2 wird ignoriert. Angeboten wird nur eine **neuere** Version (kein Downgrade, weil
   Migrationen nur vorwärts laufen). Release-Notizen aus dem GitHub-Release werden angezeigt.
   Repo ist öffentlich, also kein Token nötig; optional `PISTONARY_GITHUB_TOKEN`.
3. **Klick „Jetzt aktualisieren"** (nur Admin, eigener Navigationseintrag „System", nicht unter Einstellungen):
   - Zuerst automatisches Datenbank-Backup (`VACUUM INTO /data/backups/pre-update-<alt>-<neu>-<UTC-Zeitstempel>.db`, z. B. `…-20261205-080000.db`).
   - Dann schreibt der Server den Ziel-Tag in eine **Signaldatei** `selfupdate.request` im gemounteten
     Verzeichnis `/signal` (Host: `./host-signal`). Der Tag wird vorher streng geprüft
     (`^v(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})\.(0|[1-9][0-9]{0,5})$`), weil er auf dem Host in git-Befehlen landet.
4. **Host-Watcher** (systemd `pistonary-selfupdate.path` + `.service`, installiert per
   `sudo sh deploy/host-watcher/install.sh`):
   - Die Signaldatei wird zuerst atomar in einen privaten root-Arbeitsordner verschoben (TOCTOU-Schutz,
     Symlinks/FIFOs/Verzeichnisse werden verworfen), Größenlimit 1 KB, älter als 10 Minuten → verwerfen.
   - Tag streng prüfen, `git fetch --tags` mit `timeout 600` (MSM-Learning v1.1.1), als Besitzer des
     Repo-Ordners.
   - Vorfahren-Prüfung: Der aktuelle Stand muss ein echter Vorfahre des Tags sein (kein Downgrade).
     Zeigt der Tag auf denselben Commit, wird nur neu gebaut (Relabel: richtige Versionsnummer, kein
     Checkout).
   - Verweigert das Update, wenn versionierte Dateien lokal geändert sind (Anpassungen gehören in `.env`
     oder `docker-compose.override.yml`).
   - `git checkout -f refs/tags/<tag>`, dann
     `PISTONARY_VERSION=<tag> docker compose up -d --build --wait --wait-timeout 180 pistonary`. Compose
     baut zuerst; `--wait` wartet auf den Healthcheck.
   - Schlägt Build oder Start fehl: Checkout zurücksetzen und die vorherige Version (Tag oder Kurz-SHA)
     neu bauen und starten; der Ausgang steht im Protokoll.
   - Protokoll nach `/var/log/pistonary-selfupdate.log` (per logrotate rotiert) und ins Journal.
5. **Oberfläche während des Updates:** Hinweis „Update läuft, Pistonary startet gleich neu", die Seite
   fragt `/api/system/version` ab, bis die neue Version antwortet, und lädt dann neu. Nach 10 Minuten
   ohne neue Version: Fehlermeldung mit Verweis auf das Protokoll.

**Container-Seite:** Der Container braucht **keinen** Docker-Socket und keine Host-Rechte – er schreibt
nur eine Datei. Alles Privilegierte macht der Host-Watcher.

**Admin-Rolle:** Der erste registrierte Benutzer wird Admin (`users.is_admin`). Nur Admins sehen
„System" (Version, Update, später Registrierung freigeben, Backups). Weitere Admins ernennen kommt mit der
Benutzerverwaltung (Phase 10).

**Einstellungen und Konten (Phase 10):** `users.settings` ist ein Struct in `internal/prefs`; `PATCH /api/settings`
ändert nur genannte Werte, unbekannte Schlüssel bleiben erhalten, `GET /api/auth/me` liefert die Einstellungen
mit. Die Schwellen für „bald fällig“ sind die des anfragenden Benutzers. Admin-Rechte werden je Anfrage
gelesen; Änderungen an Benutzern prüfen Rechte und letzten Admin in derselben Transaktion. Registrierung:
`PISTONARY_ALLOW_SIGNUP=false` gewinnt, sonst gilt der Schalter `registration.open` in `app_settings` (übersteht
wie `backup.*` die Wiederherstellung); der erste Benutzer darf immer. Mit vorläufigem Passwort sind nur
`/api/auth/me`, Abmelden und die Passwortänderung erlaubt.

**Komfort (Phase 10, Teil B):**
- `internal/due` sammelt Fälligkeiten (Wartung, Vormerkung, Reifen) aus den Fachpaketen; nichts davon wird
  gespeichert. Grundlage für Discord und iCal.
- Discord (`internal/remind`, Migration 0014): Adresse nur `https` zu Discord, ohne Port, Anmeldedaten und
  Weiterleitungen; sie erscheint in keiner Antwort, keinem Export und keinem Log. Gemerkt wird je Eintrag und
  Fälligkeitszyklus die höchste gemeldete Stufe, erst nach erfolgreichem Versand. Ein Lauf je Tag, bei Fehlern
  höchstens drei Versuche im Stundenabstand. Während HTTP ist keine Datenbankverbindung belegt. Benutzer mit
  vorläufigem Passwort werden übersprungen.
- iCal (`internal/feed`): 256-Bit-Token, gespeichert als SHA-256, unbekannte Adressen immer 404.
- Wiederherstellung: Kalender-Adressen werden gelöscht (eine widerrufene käme sonst zurück), Discord bekommt
  `rebaseline` und übernimmt den Stand ohne Nachricht.
- Rückgängig (`internal/undo`): **Löschen wirkt sofort, der Server hält die Zeilen eine Minute im Speicher**
  und legt sie bei `POST /api/undo/{token}` wieder an. So stimmen Listen und Summen ohne Sonderfälle, und ein
  geschlossener Tab verliert nichts (anders als beim verzögerten Löschen im Browser; Spalten wie `deleted_at`
  müsste jede Abfrage beachten). Bild-Dateien eines Termins bleiben bis zum Ablauf liegen; bleibt wegen eines
  Neustarts etwas übrig, räumt der Start es in den Papierkorb. Inzwischen gelöschte Fahrzeuge oder Verweise
  verhindern das Zurückholen.
- PWA: `web/src/sw/sw.js` speichert nur die Oberfläche (Liste und Version setzt der Build), nie `/api/`,
  `/healthz` oder `/kalender/`. Offline-Daten liegen in IndexedDB je angemeldetem Benutzer; offline
  geschrieben werden nur neue Tankungen, mit `refuelings.idem_key` gegen Doppelte. Weicht eine Wiederholung
  von der schon gespeicherten Tankung ab, antwortet der Server mit 409.
- Die Oberfläche wird mit einer Content-Security-Policy ausgeliefert (nur eigener Server).

**Release-Prozess:** Gitflow wie MSM: `release/*` nach `main`, Semver-Tag `vX.Y.Z`, GitHub-Release mit
Notizen (`gh release create`). Erst das Release macht ein Update im Pistonary sichtbar.

**Erst-Installation v2 auf dem Homeserver** (einmalig von Hand, danach per Knopf): Repo-Ordner auf
den ersten v2-Tag auschecken, `host-signal`-Ordner anlegen, Host-Watcher installieren,
`docker compose up -d --build`.

**Tests:** Checker gegen einen Test-HTTP-Server (Semver-Vergleich, Ignorieren von `v1-legacy`/Nicht-Semver,
kein Downgrade, GitHub-Fehler), Signaldatei (Tag-Validierung, nur Admin, Backup vorher), Watcher-Skript
mit einem lokalen Test-Repo in WSL.

## Ressourcen-Ziel

- Container-Image < 30 MB
- RAM im Leerlauf < 40 MB, CPU im Leerlauf ~0 %
- `mem_limit: 128m` in Compose als Schutzgrenze

## Verbindliche Regeln für Phase 2–10

1. Migrationen fügen nur Spalten (`ADD COLUMN`) oder neue Tabellen hinzu. Tabellen-Rebuilds nur mit der ersten Zeile `-- pistonary:foreign-keys-off`.
2. Store-Code prüft `cars.Access`, bevor eine Transaktion geöffnet wird, und nutzt `*sql.DB` nie innerhalb einer Transaktion oder während über Zeilen iteriert wird (eine Verbindung, sonst Deadlock). Schreibzugriffe auf Einträge geteilter Fahrzeuge laufen zusätzlich über `cars.Store.Write`: Zugriff und Wählbarkeit der Wartungsart (`cars.Selectable`) werden in der Schreibtransaktion auf dem tx-Handle erneut geprüft, denn die Freigabe kann dazwischen enden.
3. Jedes neue schreibgeschützte `Car`-Feld braucht einen Round-Trip-Test im Frontend (`toInput`-Whitelist).
4. Migrationsnummern müssen branchübergreifend eindeutig sein; der Runner verweigert Duplikate.
5. Eine ältere Programmversion muss ein neueres Schema tolerieren: Migrationen bleiben additiv, damit ein Rollback nach einer Migration weiter funktioniert.
6. Der v1-Import (Phase 9) muss sicherstellen, dass mindestens ein Admin existiert. Die Backup-Aufbewahrung in Phase 9 umfasst auch `/data/backups/pre-update-*`.
7. Die Benutzerverwaltung (Phase 10) darf den letzten Admin weder entfernen noch herabstufen.
8. Jede Phase, die Daten speichert, die v1 kannte, erweitert `internal/importv1` um deren Import (mit `import_map`, idempotent, Test) und trägt die Zuordnung in der Zuordnungstabelle des Abschnitts „v1-Import“ ein.

## Git

Gitflow wie bei MSM: `feature/*` von `develop`, Release über `release/*` nach `main` mit Semver-Tag.
Das Remake läuft auf `feature/remake`. Die alte React/Express-App bleibt in der Historie von `main`
erhalten und bekommt vor dem Entfernen den Tag `v1-legacy`. Das Remake startet als `v2.0.0`.
