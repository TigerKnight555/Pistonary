package backup

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const (
	phaseStart    = ""         // noch nichts verschoben
	phaseOld      = "old"      // alten Stand beiseite legen
	phaseNew      = "new"      // neuen Stand einsetzen
	phaseRollback = "rollback" // alten Stand zurückholen
	phaseDone     = "done"     // nur noch aufräumen
)

// markerTTL: Älter eingespielt wird nichts, etwa nach einem Downgrade oder wenn
// der Neustart lange ausblieb.
const markerTTL = time.Hour

type marker struct {
	Staged string          `json:"staged"` // Ordnername unter restore/
	Phase  string          `json:"phase"`
	Had    map[string]bool `json:"had,omitempty"` // was vorher vorhanden war
	Error  string          `json:"error,omitempty"`

	CreatedAt   time.Time         `json:"createdAt"`
	Fingerprint string            `json:"fingerprint,omitempty"` // Stand der ersetzten Datenbank; "" = nicht lesbar
	Settings    map[string]string `json:"settings,omitempty"`    // backup.* gehört zur Installation, nicht zur Sicherung
	Safety      string            `json:"safety,omitempty"`      // Sicherheitskopie des alten Stands
	KeepUploads bool              `json:"keepUploads,omitempty"` // nur die Datenbank ersetzen
	Note        string            `json:"note,omitempty"`        // Einschränkung der Sicherheitskopie
	Attempts    int               `json:"attempts,omitempty"`    // begonnene Läufe des Einspielens
	Rescue      string            `json:"rescue,omitempty"`      // Ordner für unerwartete Dateien
}

func restoreDir(dataDir string) string { return filepath.Join(dataDir, "restore") }
func markerPath(dataDir string) string { return filepath.Join(restoreDir(dataDir), "pending.json") }

// preparedPath ist der fertige Marker für den Rückweg. Ihn zu aktivieren ist nur
// ein Umbenennen und klappt darum auch auf einer vollen Platte.
func preparedPath(dataDir string) string {
	return filepath.Join(restoreDir(dataDir), "rollback.json")
}

// Pending meldet, ob eine Wiederherstellung noch nicht abgeschlossen ist.
func Pending(dataDir string) bool {
	_, err := os.Stat(markerPath(dataDir))
	return !errors.Is(err, fs.ErrNotExist)
}

func writeMarker(dataDir string, m marker) error {
	if err := writeJSON(markerPath(dataDir), m); err != nil {
		return err
	}
	step("marker:" + m.Phase)
	return nil
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return writeFile(path, b)
}

// readMarker liefert nil, wenn nichts ansteht.
func readMarker(dataDir string) (*marker, error) {
	path := markerPath(dataDir)
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var m marker
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err == nil && (m.Staged == "" || m.Staged == "." || m.Staged == ".." || m.Staged != filepath.Base(m.Staged)) {
		err = errors.New("ungültiger Ordnername")
	}
	if err != nil {
		return nil, fmt.Errorf("der Marker der Wiederherstellung ist unlesbar (%w). "+
			"Liegt %s am Platz, genügt es, %s zu löschen und neu zu starten; "+
			"sonst vorher den alten Stand aus %s zurück nach %s verschieben",
			err, filepath.Join(dataDir, dbName), path, filepath.Join(restoreDir(dataDir), "old"), dataDir)
	}
	return &m, nil
}

// dropMarker nimmt eine nicht zustande gekommene Vormerkung zurück. Bliebe der
// Marker trotzdem liegen, verfiele er durch markerTTL und Fingerprint.
func dropMarker(dataDir string) error {
	if err := os.Remove(markerPath(dataDir)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return syncDir(restoreDir(dataDir))
}

// fingerprint fasst den Inhalt aller Tabellen zusammen. Sitzungen und der Stand
// der letzten Sicherung ändern sich auch ohne neue Daten und zählen nicht. Die
// Datei selbst taugt nicht zum Vergleich: SQLite schreibt sie beim Schließen um.
func fingerprint(ctx context.Context, path string) (string, error) {
	if !exists(path) {
		return "", fs.ErrNotExist
	}
	db, err := openSQLite(path, "")
	if err != nil {
		return "", err
	}
	defer db.Close()
	names, err := tables(ctx, db)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, table := range slices.Sorted(slices.Values(names)) {
		where := ""
		switch table {
		case "sessions":
			continue
		case "app_settings":
			where = ` WHERE key NOT IN ('` + keyResult + `', '` + keySecond + `')`
		}
		fmt.Fprintf(h, "%q\n", table)
		rows, err := db.QueryContext(ctx, `SELECT * FROM "`+strings.ReplaceAll(table, `"`, `""`)+`"`+where)
		if err != nil {
			return "", err
		}
		cols, err := rows.Columns()
		if err != nil {
			rows.Close()
			return "", err
		}
		values, targets := make([]any, len(cols)), make([]any, len(cols))
		for i := range values {
			targets[i] = &values[i]
		}
		for rows.Next() {
			if err := rows.Scan(targets...); err != nil {
				rows.Close()
				return "", err
			}
			for _, v := range values {
				fmt.Fprintf(h, "%T %q ", v, fmt.Sprint(v))
			}
			fmt.Fprintln(h)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return "", err
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
