package backup

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// newestFirst sortiert nach dem Zeitstempel im Namen, nicht nach Änderungsdatum.
func newestFirst(names []string, pattern *regexp.Regexp) {
	stamp := func(name string) string { return pattern.FindStringSubmatch(name)[1] }
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(stamp(b), stamp(a)) })
}

func matching(dir string, pattern *regexp.Regexp) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && pattern.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names, nil
}

func remove(dir string, names []string) {
	for _, name := range names {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			log.Printf("alte Sicherung %s löschen: %v", name, err)
		}
	}
	if len(names) > 0 {
		if err := syncDir(dir); err != nil {
			log.Printf("Sicherungen aufräumen: %v", err)
		}
	}
}

// present liefert, welche der eigenen Sicherungen noch in dir liegen, neueste
// zuerst.
func present(dir string, own []string) ([]string, error) {
	names, err := matching(dir, backupName)
	if err != nil {
		return nil, err
	}
	names = slices.DeleteFunc(names, func(name string) bool { return !slices.Contains(own, name) })
	newestFirst(names, backupName)
	return names, nil
}

// expired wählt aus den eigenen Sicherungen (neueste zuerst) die überzähligen.
// Es bleiben die neuesten keep, dazu die neueste jedes der letzten keep Tage mit
// Sicherung (viele Läufe an einem Tag verdrängen so keine älteren Tage) und immer
// created: Bei falsch gehender Uhr sieht die eben angelegte Datei alt aus.
func expired(names []string, keep int, created string) []string {
	days := map[string]bool{}
	var out []string
	for i, name := range names {
		day := backupName.FindStringSubmatch(name)[1][:8]
		daily := !days[day] && len(days) < keep
		if i < keep || daily || name == created {
			days[day] = true
			continue
		}
		out = append(out, name)
	}
	return out
}

// pruneOwn löscht überzählige eigene Sicherungen. Dateien, die diese
// Installation nicht angelegt hat, rührt es nie an.
func pruneOwn(dir string, own []string, keep int, created string) {
	names, err := present(dir, own)
	if err != nil {
		log.Printf("Sicherungen aufräumen: %v", err)
		return
	}
	remove(dir, expired(names, keep, created))
}

// pruneSafety behält die neuesten Sicherheitskopien einer Art und immer created.
func pruneSafety(dir string, pattern *regexp.Regexp, created string) {
	names, err := matching(dir, pattern)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("Sicherungen aufräumen: %v", err)
		}
		return
	}
	newestFirst(names, pattern)
	if len(names) <= keepSafety {
		return
	}
	remove(dir, slices.DeleteFunc(names[keepSafety:], func(name string) bool { return name == created }))
}

// removeStale entfernt Reste abgebrochener Läufe (nur eigene Zwischendateien),
// die mindestens so alt sind wie age; jüngere gehören vielleicht einem anderen
// Prozess.
func removeStale(dir string, age time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !strings.HasPrefix(e.Name(), tmpPrefix) || time.Since(info.ModTime()).Abs() < age {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			log.Printf("Reste einer Sicherung löschen: %v", err)
		}
	}
}
