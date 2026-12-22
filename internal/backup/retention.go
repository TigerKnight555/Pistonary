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

// prune behält die neuesten keep Dateien, die genau zum Muster passen. Neu
// entscheidet der Zeitstempel im Namen, nicht das Änderungsdatum.
func prune(dir string, pattern *regexp.Regexp, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			log.Printf("Sicherungen aufräumen: %v", err)
		}
		return
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && pattern.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	stamp := func(name string) string { return pattern.FindStringSubmatch(name)[1] }
	slices.SortFunc(names, func(a, b string) int { return strings.Compare(stamp(b), stamp(a)) })
	for i := keep; i < len(names); i++ {
		if err := os.Remove(filepath.Join(dir, names[i])); err != nil {
			log.Printf("alte Sicherung %s löschen: %v", names[i], err)
		}
	}
}

// pruneAll läuft nur nach einer erfolgreichen Sicherung.
func pruneAll(dir string, keep int) {
	prune(dir, backupName, keep)
	for _, p := range []*regexp.Regexp{preUpdateName, preImportName, preRestoreName} {
		prune(dir, p, keepSafety)
	}
}

// removeStale entfernt Reste abgebrochener Läufe (nur eigene Zwischendateien).
func removeStale(dir string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		info, err := e.Info()
		if err != nil || !strings.HasPrefix(e.Name(), tmpPrefix) || time.Since(info.ModTime()) < time.Hour {
			continue
		}
		if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
			log.Printf("Reste einer Sicherung löschen: %v", err)
		}
	}
}
