# Pistonary

Fahrzeugverwaltung für den eigenen Server: Fahrzeuge, Tankbuch, Wartung und Kosten.

Version 2 ist eine Neuentwicklung auf Basis des Prototyps in `prototype/pistonary.html`.
Die alte React/Express-Version liegt unter dem Tag `v1-legacy`.

## Stand

Alle Phasen der Roadmap sind umgesetzt. Roadmap und Architektur:
[docs/specs/2026-11-28-remake-architektur.md](docs/specs/2026-11-28-remake-architektur.md).

Unter einem Fahrzeug gibt es den Teilekatalog („Teile“) und die Einkaufsliste (auch auf dem Dashboard). An
Werkstattterminen hängen bis zu 10 Belege und Fotos, unter „Fahrzeugdaten (FIN)“ bis zu 5 Fotos vom
Typenschild (JPEG/PNG, auf höchstens 2000 × 2000 Punkte verkleinert).

## Installation mit Docker

```bash
git clone https://github.com/TigerKnight555/Pistonary.git
cd Pistonary
git checkout vX.Y.Z   # neuestes Release einsetzen
PISTONARY_VERSION=vX.Y.Z docker compose up -d --build
```

Ohne `PISTONARY_VERSION` zeigt Pistonary als Version „dev" an und erkennt Updates nicht richtig.

Danach `http://<server>:3001` öffnen und ein Konto registrieren.

**Anpassungen** (Port, Registrierung usw.) gehören nur in eine `.env` oder eine
`docker-compose.override.yml`. Versionierte Dateien werden bei Updates zurückgesetzt; der Host-Watcher
verweigert das Update, wenn versionierte Dateien geändert wurden.

Die Daten (SQLite-Datenbank) liegen im Docker-Volume `pistonary-data`.

### Umstieg von v1

Daten der alten Version 1 (React/Express) lassen sich übernehmen, siehe „Daten aus v1 übernehmen“ unten.
Reihenfolge beim Umstieg:

1. Die v1-Datenbank sichern. Version 1 speichert sie im Container, nicht im `./data`-Ordner:

   ```bash
   docker exec pistonary find / -name "*.sqlite" -not -path "*/node_modules/*"
   docker cp pistonary:/app/src/database/pistonary.sqlite ./v1-backup.sqlite
   ```

   Den Pfad im zweiten Befehl an die Ausgabe des ersten anpassen.
2. Den v1-Container stoppen und entfernen: `docker compose down` im alten v1-Checkout. Beide Versionen
   verwenden `container_name: pistonary` und können nicht nebeneinander laufen.
3. v2-Tag auschecken, Host-Watcher installieren (siehe „Update per Knopf") und mit
   `PISTONARY_VERSION=vX.Y.Z docker compose up -d --build` starten.

### Daten aus v1 übernehmen

Voraussetzung: die v1-Datenbank liegt als Sicherung auf dem Server (hier `~/pistonary-v1-backup.sqlite`,
siehe „Umstieg von v1“). Die Datei wird nur gelesen. Die Befehle im Repo-Ordner auf dem Server ausführen.

Zuerst ein Probelauf, der nur anzeigt, was übernommen würde:

```bash
docker compose run --rm --no-deps -v ~/pistonary-v1-backup.sqlite:/import/v1.sqlite:ro pistonary import-v1 --dry-run /import/v1.sqlite
```

Dann derselbe Befehl ohne `--dry-run`:

```bash
docker compose run --rm --no-deps -v ~/pistonary-v1-backup.sqlite:/import/v1.sqlite:ro pistonary import-v1 /import/v1.sqlite
```

- Übernommen werden Benutzer, Fahrzeuge samt Fahrzeugbild (JPEG/PNG), Tankungen und Wartungen. Der Import lässt sich nach jedem Release **erneut ausführen**: er
  übernimmt nur neu unterstützte Daten und erzeugt keine Doppelungen.
- Vor dem Schreiben legt der Import ein Backup der v2-Datenbank an (`backups/pre-import-v1-*.db`).
- Benutzer behalten ihr v1-Passwort. Existiert in v2 schon ein Konto mit derselben E-Mail, werden die
  v1-Fahrzeuge diesem Konto zugeordnet; sein Passwort bleibt unverändert.
- Nicht übernommene Werte (z. B. ein unbekannter Kraftstoff) erscheinen als Warnung im Bericht.

### Sicherung

Pistonary sichert sich selbst: täglich (Standard 02:30, Ortszeit) entsteht unter `/data/backups` eine Datei
`pistonary-JJJJMMTT-HHMMSS.zip` mit Datenbank und allen Bildern (Fahrzeugbilder, Belege, Fotos, Typenschilder). War der Server zur Uhrzeit aus, wird kurz nach
dem Start nachgeholt; nach einem Fehler folgt nach einer Stunde ein neuer Versuch (höchstens drei je Tag).
Uhrzeit, Anzahl aufbewahrter Sicherungen (Standard 14) und „Jetzt sichern“ stehen unter **System**, dort
auch Herunterladen und Löschen. Sicherheitskopien vor Updates, Importen und Wiederherstellungen bleiben
zusätzlich erhalten (je die neuesten fünf).

Aufgeräumt wird vorsichtig:

- Die neueste Sicherung jedes Tages bleibt für so viele Tage, wie Sicherungen eingestellt sind; mehrere
  Läufe an einem Tag verdrängen also keine älteren Tage.
- Pistonary löscht nur Sicherungen, die diese Installation selbst angelegt hat. Dateien einer früheren
  Installation bleiben liegen, bis sie jemand von Hand löscht.
- Jede neue Sicherung wird probeweise wie bei einer Wiederherstellung geprüft. Fällt das schlecht aus oder
  sind plötzlich weniger als halb so viele Benutzer oder Fahrzeuge gespeichert, steht unter **System** eine
  Warnung und alte Sicherungen bleiben liegen (bei geschrumpften Daten 30 Tage lang).

**Eine Sicherung enthält die Daten aller Benutzer samt Passwort-Hashes.** Entsprechend aufbewahren.
Sitzungen sind nicht enthalten.

#### Zweites Ziel (empfohlen)

Eine Sicherung auf derselben Platte hilft nicht, wenn die Platte ausfällt. Ist `PISTONARY_BACKUP_DIR`
gesetzt, wird jede tägliche oder manuelle Sicherung zusätzlich dorthin kopiert (mit derselben
Aufbewahrung; ist das Ziel voll, weichen die ältesten eigenen Sicherungen). Schlägt das fehl oder antwortet
das Ziel nicht, bleibt die erste Sicherung erhalten und unter **System** steht ein Hinweis. Beispiel für ein eingehängtes NAS, als `docker-compose.override.yml` neben `docker-compose.yml`:

```yaml
services:
  pistonary:
    volumes:
      - /mnt/nas/pistonary:/backup2
    environment:
      PISTONARY_BACKUP_DIR: /backup2
```

```bash
sudo mkdir -p /mnt/nas/pistonary && sudo chown 10001 /mnt/nas/pistonary
docker compose up -d
```

Der Ordner muss existieren und für die Benutzer-ID 10001 beschreibbar sein. Empfohlen ist ein eigener
Ordner je Installation. Teilen sich mehrere einen, überschreiben sie sich nicht (bei gleichem Namen
bekommt die Kopie den nächsten freien Zeitstempel), die Dateien lassen sich aber nicht auseinanderhalten.

Von Hand sichern (auch bei laufendem Server):

```bash
docker compose exec pistonary pistonary backup
```

#### Vollständige Kopie von Hand

Wer das gesamte Volume kopieren will (samt älterer Sicherungen), hält den Container dafür an:

```bash
docker compose stop
docker run --rm -v pistonary_pistonary-data:/data -v "$PWD":/backup alpine tar czf /backup/pistonary-backup.tgz -C /data .
docker compose start
```

Bilddateien ohne Datenbankeintrag löscht Pistonary nicht sofort: Beim Start wandern sie nach
`/data/uploads/.trash`, kommen zurück, sobald die Datenbank wieder auf sie verweist, und werden erst nach
90 Tagen gelöscht.

### Wiederherstellen

Unter **System** eine vorhandene Sicherung wählen oder eine Datei hochladen (bis 2 GB). Pistonary prüft sie
und zeigt, was sie enthält; erst nach Eingabe von `WIEDERHERSTELLEN` passiert etwas. Dann wird der jetzige
Stand als `pre-restore-….zip` gesichert, Pistonary startet neu (`restart: unless-stopped`) und spielt die
Sicherung vor dem Öffnen der Datenbank ein. Bis zum Neustart nimmt Pistonary keine Änderungen an. Scheitert
das Einspielen, bleibt der bisherige Stand. Danach müssen sich alle neu anmelden. Die Einstellungen der
Sicherung (Uhrzeit, Anzahl) bleiben, wie sie vorher waren. Ohne Docker (lokale Entwicklung) beendet sich das Programm nur; bitte von Hand neu
starten.

Eine bestätigte Wiederherstellung verfällt mit einem Hinweis unter **System**, wenn der Neustart länger als
eine Stunde ausbleibt, sich die Daten seitdem geändert haben oder ein anderer Prozess sie benutzt.

**Ältere Version starten (Downgrade):** Versionen vor v2.6.0 kennen die Wiederherstellung nicht. Vorher
prüfen, dass `/data/restore/pending.json` nicht existiert; sonst zuerst die jetzige Version einmal starten,
damit sie die Wiederherstellung abschließt. Sicherungen einer neueren Datenbank lassen sich nur mit der
neueren Version wiederherstellen; Pistonary warnt dann bei jeder Sicherung.

#### Wenn Pistonary nicht mehr startet

Die Wiederherstellung geht auch auf der Kommandozeile, bei **gestopptem** Server:

```bash
docker compose stop
docker compose run --rm --no-deps pistonary restore /data/backups/pistonary-JJJJMMTT-HHMMSS.zip
docker compose start
```

Vorhandene Sicherungen zeigt
`docker compose run --rm --no-deps --entrypoint ls pistonary /data/backups`. Liegt die Datei auf dem Server,
wird sie eingebunden (sie muss für die Benutzer-ID 10001 lesbar sein):

```bash
docker compose run --rm --no-deps -v ~/sicherung.zip:/import/sicherung.zip:ro pistonary restore /import/sicherung.zip
```

Der Befehl prüft die Datei genauso wie die Oberfläche, sichert vorher den jetzigen Stand und bricht ab, wenn
die Datenbank noch in Benutzung ist. Ist der jetzige Stand nicht mehr lesbar, kopiert er Datenbank und
Bilder unverändert nach `/data/backups/rettung-…`. Größengrenzen gelten hier nicht.

Auch die reinen Datenbankkopien `pre-update-….db` und `pre-import-v1-….db` nimmt der Befehl an (die
Oberfläche nicht). Sie ersetzen nur die Datenbank, die vorhandenen Bilder bleiben:

```bash
docker compose run --rm --no-deps pistonary restore /data/backups/pre-update-vA.B.C-vX.Y.Z-JJJJMMTT-HHMMSS.db
```

Liegt nach einem Abbruch ein Ordner `/data/rettung-…`, enthält er Dateien, mit denen die Wiederherstellung
nicht gerechnet hat; er kann nach einem Blick hinein gelöscht werden. `/data/pistonary.lock` ist eine leere
Sperrdatei und bleibt liegen.

### Fahrzeuge teilen

Auf der Fahrzeugseite unter „Teilen“ gibt der Besitzer die E-Mail eines registrierten Benutzers an (höchstens 20
je Fahrzeug), etwa für ein Familienauto. Mitbenutzer sehen alles zu diesem Fahrzeug und dürfen Einträge
erfassen, ändern und löschen. Stammdaten, Bild, FIN-Daten, Teilen und Löschen bleiben beim Besitzer. Er kann die
Freigabe jederzeit entfernen, Mitbenutzer können sie selbst beenden; die Einträge bleiben beim Fahrzeug. Löscht
der Besitzer sein Konto, ist das Fahrzeug auch für die anderen weg. Nach einer Wiederherstellung gelten die
Freigaben des gesicherten Stands.

Eine Freigabe wirkt sofort, ohne Zustimmung der anderen Person, und zeigt ihr den Kontonamen des Besitzers.

**Zurück auf v2.8.0:** Vorher alle Freigaben beenden. Solange die ältere Version läuft, weder Konten noch
Wartungsarten löschen.

### Fahrzeugmappe

Auf der Fahrzeugseite fasst „Fahrzeugmappe“ Fahrzeugdaten, Wartungen, Reparaturen, Umbauten, Reifen und Ausstattung
zusammen, zum Drucken oder als PDF. Kennzeichen und FIN, Fälligkeiten, Kosten und Notizen lassen sich an- und
abwählen. Belegfotos sind nicht enthalten.

### Eigene Daten exportieren

Unter „Einstellungen“, „Handy-App und Daten“ lädt „Meine Daten exportieren“ die eigenen Daten samt Einstellungen als JSON herunter (ohne Bilddaten, von
Bildern und Belegen nur die Angaben dazu, und ohne Passwort-Hash). Enthalten sind die eigenen Fahrzeuge, nicht die
mit einem geteilten. Einen Import dieser Datei gibt es nicht; zum Zurückholen dient die Sicherung.

### Einstellungen, Konto und Benutzer

Unter „Einstellungen“ wählt jeder Design (System/Hell/Dunkel), Farben (auch aus dem Foto des gewählten
Fahrzeugs), die Einheit für neue Fahrzeuge, die Diagramme im Tankbuch und ab wann etwas „bald fällig“ ist.
Dort liegen auch Name, E-Mail, Passwort, „Alle anderen Geräte abmelden“ und das Löschen des eigenen Kontos.

Admins verwalten unter „System“ die Benutzer: anlegen, Admin-Rechte vergeben und entziehen, ein vorläufiges
Passwort setzen (muss bei der nächsten Anmeldung geändert werden) und Konten samt Fahrzeugen löschen. Der
letzte Admin mit endgültigem Passwort kann weder gelöscht noch herabgestuft werden oder ein vorläufiges
Passwort bekommen. Auf schmalen Bildschirmen führt ein Knopf in den Einstellungen zu „System“.

Nach zehn Passwortversuchen ist ein Konto für den jeweiligen Absender 15 Minuten gesperrt; außerdem sind je
Absender höchstens 60 Anmeldungen und Registrierungen in 15 Minuten möglich. Absender ist die IP-Adresse (bei
IPv6 das /64-Netz). Hinter einem Reverse-Proxy haben alle dieselbe Adresse, und Fremde könnten dich
aussperren: dann `PISTONARY_TRUSTED_PROXIES` setzen.

#### Passwort vergessen

Auf der Anmeldeseite führt „Passwort vergessen?“ zu einem Einmal-Code (15 Minuten gültig, höchstens fünf Versuche),
mit dem man selbst ein neues Passwort setzt, oder zu einem Admin:

- **Code per E-Mail:** Ein Admin trägt unter „System“, „E-Mail-Versand“ ein vorhandenes Postfach ein (SMTP mit STARTTLS
  oder SSL/TLS; unverschlüsselt wird nie gesendet). „Testmail“ prüft die Angaben. Die Zugangsdaten stehen in der
  Datenbank und damit auch in den Sicherungen, werden aber nie wieder angezeigt: am besten ein eigenes Postfach
  und ein App-Passwort verwenden. Der Code geht an die E-Mail-Adresse des Kontos.
- **Code über Discord:** Wer unter „Einstellungen“, „Erinnerungen“ „Passwort vergessen: Code hierher senden“
  eingeschaltet hat, bekommt den Code auch in seinen Kanal. Das ist ab Werk aus und verlangt zum Einschalten das
  Passwort, denn wer den Kanal lesen kann, kommt damit ins Konto: nur einen privaten Kanal verwenden.
- **Über einen Admin:** Ließ sich kein Code verschicken, erscheint unter „System“, „Benutzer“ der Vermerk
  „Passwort vergessen“, und die anderen Admins mit Discord bekommen eine Nachricht. „Passwort zurücksetzen“ vergibt
  ein vorläufiges Passwort.

Die Seite verrät nicht, ob es ein Konto zu einer E-Mail gibt.

Kommt kein Admin mehr hinein, setzt man das Passwort auf der Kommandozeile. Der Server darf dabei laufen.

```bash
docker compose exec pistonary pistonary reset-password du@example.org
```

Der Befehl fragt das neue Passwort ab (am Terminal unsichtbar; sonst weist er darauf hin, dass die Eingabe sichtbar
ist) und nimmt es nie als Argument. Er beendet
alle Sitzungen des Kontos; bei der nächsten Anmeldung muss das Passwort geändert werden. Eine laufende
Sperre nach Fehlversuchen endet nach 15 Minuten oder mit einem Neustart des Servers.

### Konfiguration

Über Umgebungsvariablen, z. B. in einer `.env` neben `docker-compose.yml`:

| Variable | Standard | Bedeutung |
|---|---|---|
| `PISTONARY_PORT` | `3001` | Port auf dem Host |
| `PISTONARY_ALLOW_SIGNUP` | `true` | `false` schließt die Registrierung fest (außer für den ersten Benutzer). Sonst schalten Admins sie unter „System“ ein und aus. |
| `PISTONARY_SECURE_COOKIES` | `false` | `true`, wenn Pistonary hinter einem HTTPS-Reverse-Proxy läuft |
| `PISTONARY_TRUSTED_PROXIES` | – | IP-Adressen oder Netze (CIDR) der Reverse-Proxys, durch Komma getrennt. Nur von ihnen wird `X-Forwarded-For` ausgewertet, sonst ignoriert. |
| `PISTONARY_VERSION` | `dev` | Version, die beim Build eingebaut und angezeigt wird (Release-Tag, z. B. `v2.0.0`) |
| `PISTONARY_SIGNAL_DIR` | – | Ordner für die Update-Signaldatei; setzt `docker-compose.yml` selbst (`/signal`) |
| `PISTONARY_BACKUP_DIR` | – | Zweites Ziel für Sicherungen, siehe „Zweites Ziel“ |
| `PISTONARY_UPDATE_REPO` | `TigerKnight555/Pistonary` | GitHub-Repo (`owner/name`), in dem nach Releases gesucht wird |
| `PISTONARY_GITHUB_TOKEN` | – | Optionaler GitHub-Token gegen Rate-Limits oder für private Repos |

`docker-compose.yml` reicht `PISTONARY_TRUSTED_PROXIES` nicht durch. Dafür daneben eine
`docker-compose.override.yml` anlegen, mit der Adresse, unter der Pistonary den Proxy sieht (im
Docker-Netz meist dessen Container- oder Gateway-Adresse, nicht die öffentliche):

```yaml
services:
  pistonary:
    environment:
      PISTONARY_TRUSTED_PROXIES: "172.18.0.1"
```

Nur Proxys eintragen, die `X-Forwarded-For` selbst setzen oder ergänzen, und keine Netze, aus denen auch
Benutzer kommen.

### Update

```bash
git fetch --tags && git checkout vX.Y.Z && PISTONARY_VERSION=vX.Y.Z docker compose up -d --build
```

Ohne `PISTONARY_VERSION` zeigt die Oberfläche die Version „dev".

### Update per Knopf

Pistonary kann sich selbst aktualisieren: Unter **System** (nur für Admins; Admin ist der zuerst
registrierte Benutzer) steht die installierte und die neueste Version mit den Release-Notizen. Ein
Klick auf „Aktualisieren" sichert die Datenbank (`/data/backups`) und beauftragt einen kleinen
Host-Dienst, den Release-Stand auszuchecken und den Container neu zu bauen.

Einmalig einrichten (im Repo-Ordner auf dem Server):

```bash
sudo sh deploy/host-watcher/install.sh
docker compose up -d
```

Protokoll: `/var/log/pistonary-selfupdate.log` bzw. `journalctl -t pistonary-selfupdate`.
Schlägt Build oder Start fehl, setzt der Watcher den Checkout zurück und startet die vorherige Version
neu; den Ausgang zeigt das Protokoll.

Der Watcher in `/usr/local/bin` wird durch ein Selbst-Update nicht aktualisiert. Steht in den
Release-Notizen, dass er sich geändert hat, erneut `sudo sh deploy/host-watcher/install.sh` ausführen.
Release-Tags dürfen nie verschoben oder neu erstellt werden.

### Erinnerungen, Kalender, Handy

**E-Mail oder Discord:** Hat ein Admin den E-Mail-Versand eingerichtet („System“), gehen Erinnerungen auf Wunsch an
die Adresse des Kontos. Für Discord dort unter Kanal bearbeiten → Integrationen → Webhooks eine Adresse erzeugen und
unter „Einstellungen“ eintragen. Gemeldet werden fällige Wartungen samt HU, Vormerkungen mit Termin und
Reifenwarnungen, je Eintrag einmal bei „bald fällig“ und einmal bei „überfällig“. Nach dem Einrichten kommt eine
Übersicht. Geprüft wird täglich zur gewählten Uhrzeit in der Zeitzone des Servers (das Docker-Image setzt
`TZ=Europe/Berlin`); war der Server aus, wird einmal nachgeholt. Kennt Discord den Webhook nicht mehr, schaltet sich die
Erinnerung mit einer Meldung ab. Die Adresse ist ein Geheimnis: Sie wird nie wieder angezeigt, steht nicht im
Export, aber in der Datenbank und damit auch in den Sicherungen.

Administratoren bekommen auf demselben Weg Bescheid, wenn die Sicherung auf dem Server oder die Kopie ins zweite
Ziel fehlschlägt: zur gewählten Uhrzeit, danach wöchentlich, solange es dabei bleibt, und einmal, wenn es wieder
klappt. Das lässt sich unter „Einstellungen“ abwählen. Ist der Server selbst aus, kommt keine Nachricht.

**Kalender-Abo:** „Adresse erzeugen“ liefert `…/kalender/<Token>.ics` für Kalender-Apps. Jeder mit der Adresse
kann den Kalender lesen (Wartungen, HU, Vormerkungen; keine Preise, FIN oder Kennzeichen). Sie wird nur
einmal angezeigt; neu erzeugen oder abschalten macht die alte ungültig. Auch ein neues
Passwort (geändert oder zurückgesetzt) schaltet die Adresse ab. Ein Kalender-Dienst im Internet
erreicht nur eine von außen erreichbare Adresse.

**Handy und offline:** Über „Zum Startbildschirm hinzufügen“ startet Pistonary wie eine App. Offline
funktioniert nur über HTTPS oder `localhost` (Browser-Vorgabe): Dann sind die zuletzt gesehenen Daten lesbar
und neue Tankungen werden gespeichert und später übertragen. Beim Abmelden werden die gespeicherten Daten
gelöscht, wartende Tankungen bleiben bis zur nächsten Anmeldung auf dem Gerät. Wird ohne Verbindung abgemeldet, holt die
Oberfläche die Abmeldung beim Server nach, sobald er erreichbar ist.

**Einbetten:** Pistonary lässt sich nicht mehr in fremde Seiten (iframe, z. B. Home-Server-Dashboards)
einbetten (`frame-ancestors 'none'`).

**Zurück auf v2.7.0:** Vorher auf jedem Gerät die wartenden Tankungen übertragen. Die ältere Oberfläche kennt
die Warteschlange nicht.

**Rückgängig:** Nach dem Löschen eines Eintrags bietet eine Meldung etwa 7 Sekunden „Rückgängig“ an.
Fahrzeuge, Benutzer und Sicherungen fragen weiterhin vorher.

Nach einer Wiederherstellung sind Kalender-Adressen ungültig (neu erzeugen); Discord übernimmt den Stand
still, ohne alles erneut zu melden.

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

## Release (Entwicklung)

1. `release/vX.Y.Z` von `develop` abzweigen, nach `main` mergen, zurück nach `develop` mergen.
2. Tag setzen und pushen: `git tag vX.Y.Z && git push origin main vX.Y.Z`
3. GitHub-Release anlegen: `gh release create vX.Y.Z --title "vX.Y.Z" --notes "…"`

Erst das GitHub-Release macht das Update in Pistonary sichtbar. Nur Tags der Form `vX.Y.Z` zählen.

## Lizenz

Siehe [LICENSE](LICENSE).
