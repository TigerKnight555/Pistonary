package backup

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
)

// Das zweite Ziel ist meist ein Netzlaufwerk. Fällt es aus, können Zugriffe
// darauf unbegrenzt hängen. Darum läuft alles, was es berührt, in einer eigenen
// Goroutine, auf die niemand länger als stall ohne Fortschritt wartet.

// Für Tests ersetzbar.
var (
	stat  = os.Stat
	stall = 2 * time.Minute
)

const copyChunk = 32 << 20 // so viel wird am Stück geschrieben und gesichert

var (
	errStalled  = apperr.Invalid("Das zweite Ziel antwortet nicht.")
	errCopying  = apperr.Invalid("Eine frühere Kopie ins zweite Ziel hängt noch.")
	msgUnfinish = "Die Kopie wurde nicht abgeschlossen."
)

type progressReader struct {
	r    io.Reader
	tick func()
}

func (p progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	p.tick()
	return n, err
}

// copyTo kopiert vollständig oder gar nicht. Der Zielordner wird nicht angelegt:
// fehlt er, ist vermutlich das Netzlaufwerk nicht eingehängt.
func copyTo(ctx context.Context, from, dir, name string, tick func()) error {
	if info, err := stat(dir); err != nil {
		return err
	} else if !info.IsDir() {
		return errors.New("Ziel ist kein Ordner")
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(dir, tmpPrefix+"*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // nach dem Umbenennen ohne Wirkung
	defer out.Close()
	for done := false; !done; tick() {
		_, err := io.CopyN(out, progressReader{ctxReader{ctx, in}, tick}, copyChunk)
		if done = errors.Is(err, io.EOF); err != nil && !done {
			return err
		}
		if err := out.Sync(); err != nil {
			return err
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.Rename(out.Name(), filepath.Join(dir, name)); err != nil {
		return err
	}
	return syncDir(dir)
}

// copySecond kopiert die Sicherung ins zweite Ziel und liefert den Fehlertext für
// den Status. mayPrune erlaubt, dort eigene alte Sicherungen zu löschen. Beim
// Herunterfahren kehrt es sofort zurück.
func (s *Service) copySecond(ctx context.Context, name string, keep int, mayPrune bool) string {
	st, err := s.store.loadSecond(ctx)
	if err != nil {
		log.Printf("Sicherung: zweites Ziel: %v", err)
		return publicError(err)
	}
	var gone []string
	save := func() {
		if err := s.store.saveSecond(ctx, st, gone); err != nil && ctx.Err() == nil {
			log.Printf("Sicherung: Stand des zweiten Ziels speichern: %v", err)
		}
	}
	if !s.copying.CompareAndSwap(false, true) {
		st.Error = errCopying.Error()
		save()
		return st.Error
	}
	st.Error = msgUnfinish // gilt, falls der Server vorher endet
	save()

	type outcome struct {
		gone []string
		err  error
	}
	copyCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var progress atomic.Int64
	done := make(chan outcome, 1)
	own := slices.Clone(st.Own)
	// Der Name im Ziel wird vor dem Kopieren gespeichert.
	reserved, recorded := make(chan string), make(chan struct{})
	record := func(name string) error {
		select {
		case reserved <- name:
		case <-copyCtx.Done():
			return copyCtx.Err()
		}
		select {
		case <-recorded:
			return nil
		case <-copyCtx.Done():
			return copyCtx.Err()
		}
	}
	go func() {
		defer s.copying.Store(false)
		gone, err := fillSecond(copyCtx, filepath.Join(s.Dir(), name), s.SecondDir, own, keep, mayPrune,
			record, func() { progress.Add(1) })
		done <- outcome{gone, err}
	}()

	timer := time.NewTicker(stall)
	defer timer.Stop()
	for seen := int64(-1); ; {
		select {
		case n := <-reserved:
			st.Own = append(st.Own, n)
			save()
			close(recorded)
		case o := <-done:
			gone = o.gone
			st.Own = without(st.Own, gone)
			if o.err == nil {
				st.Error = ""
			} else {
				log.Printf("Sicherung: zweites Ziel: %v", o.err)
				if ctx.Err() == nil {
					st.Error = secondError(o.err)
				}
			}
			save()
			return st.Error
		case <-ctx.Done():
			return st.Error
		case <-timer.C:
			now := progress.Load()
			if now == seen {
				log.Printf("Sicherung: zweites Ziel antwortet seit %s nicht", stall)
				st.Error = errStalled.Error()
				save()
				return st.Error
			}
			seen = now
		}
	}
}

// fillSecond läuft in der Goroutine und berührt nur Dateien, nie die Datenbank.
// gone sind die eigenen Namen, die nicht (mehr) im Ziel liegen, auch bei Fehlern.
func fillSecond(ctx context.Context, from, dir string, own []string, keep int, mayPrune bool,
	record func(string) error, tick func()) (gone []string, err error) {
	if _, err := stat(dir); err != nil {
		return nil, err
	}
	removeStale(dir, time.Hour)
	// Ein Abbruch kann eine leere Reservierung hinterlassen haben.
	for _, n := range own {
		if info, err := os.Lstat(filepath.Join(dir, n)); err == nil && info.Size() == 0 && time.Since(info.ModTime()) >= time.Hour {
			remove(dir, []string{n})
		}
	}
	if mayPrune {
		if err := makeRoom(from, dir, own); err != nil {
			return nil, err
		}
	}
	name, err := reserve(dir, filepath.Base(from))
	if err != nil {
		return nil, err
	}
	// Nach einem Fehler verschwindet die noch leere Reservierung.
	defer func() {
		if info, err := os.Lstat(filepath.Join(dir, name)); err == nil && info.Size() == 0 {
			if os.Remove(filepath.Join(dir, name)) == nil {
				gone = append(gone, name)
			}
		}
	}()
	if err := record(name); err != nil {
		return nil, err
	}
	step("copy")
	if err := copyTo(ctx, from, dir, name, tick); err != nil {
		return nil, err
	}
	own = append(own, name)
	if mayPrune {
		pruneOwn(dir, own, keep, name)
	}
	left, err := present(dir, own)
	if err != nil {
		return nil, nil // Nichts vergessen, was vielleicht noch da ist.
	}
	return without(own, left), nil
}

// reserve legt unter name oder, falls vergeben, unter dem nächsten freien
// Zeitstempel eine leere Datei an. Vorhandenes wird nie ersetzt, auch nicht von
// einer zweiten Installation, die gleichzeitig kopiert.
func reserve(dir, name string) (string, error) {
	m := backupName.FindStringSubmatch(name)
	if m == nil {
		return "", errors.New("unerwarteter Name der Sicherung")
	}
	at, err := time.Parse(stampLayout, m[1])
	if err != nil {
		return "", err
	}
	for range 3600 {
		f, err := os.OpenFile(filepath.Join(dir, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err == nil {
			return name, f.Close()
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		at = at.Add(time.Second)
		name = prefixBackup + at.Format(stampLayout) + ".zip"
	}
	return "", errors.New("kein freier Dateiname im zweiten Ziel")
}

// makeRoom löscht auf einem vollen Ziel die ältesten eigenen Sicherungen, aber nie
// die neueste und nur, wenn der Platz danach reicht.
func makeRoom(from, dir string, own []string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	free, ok := freeSpace(dir)
	need := uint64(info.Size())
	if !ok || free >= need {
		return nil
	}
	names, err := present(dir, own)
	if err != nil {
		return err
	}
	var old []string
	for i := len(names) - 1; i > 0 && free < need; i-- {
		if info, err := os.Stat(filepath.Join(dir, names[i])); err == nil {
			free += uint64(info.Size())
			old = append(old, names[i])
		}
	}
	if free < need {
		return syscall.ENOSPC
	}
	remove(dir, old)
	return nil
}
