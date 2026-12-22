package backup

import (
	"context"
	"errors"
	"io"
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
	save := func() {
		if err := s.store.saveJSON(ctx, keySecond, st); err != nil && ctx.Err() == nil {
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
		own []string
		err error
	}
	copyCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	var progress atomic.Int64
	done := make(chan outcome, 1)
	own := slices.Clone(st.Own)
	go func() {
		defer s.copying.Store(false)
		own, err := fillSecond(copyCtx, filepath.Join(s.Dir(), name), s.SecondDir, name, own, keep, mayPrune,
			func() { progress.Add(1) })
		done <- outcome{own, err}
	}()

	timer := time.NewTicker(stall)
	defer timer.Stop()
	for seen := int64(-1); ; {
		select {
		case o := <-done:
			if o.err == nil {
				st.Own, st.Error = o.own, ""
			} else {
				log.Printf("Sicherung: zweites Ziel: %v", o.err)
				if ctx.Err() == nil {
					st.Error = publicError(o.err)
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
func fillSecond(ctx context.Context, from, dir, name string, own []string, keep int, mayPrune bool, tick func()) ([]string, error) {
	if _, err := stat(dir); err != nil {
		return nil, err
	}
	removeStale(dir)
	if mayPrune {
		if err := makeRoom(from, dir, own); err != nil {
			return nil, err
		}
	}
	if err := copyTo(ctx, from, dir, name, tick); err != nil {
		return nil, err
	}
	own = append(own, name)
	if mayPrune {
		pruneOwn(dir, own, keep, name)
	}
	if left, err := present(dir, own); err == nil {
		own = left
	}
	return own, nil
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
