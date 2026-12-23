// Package undo macht Löschen rückgängig: Vor einem DELETE wird der betroffene
// Stand gelesen und nach Erfolg kurz im Speicher gehalten. Gelöscht wird sofort,
// Listen und Summen stimmen also ohne Sonderfälle, und ein geschlossener Tab
// verliert nichts. Die Antwort nennt im Kopf X-Undo-Token den Schlüssel für
// POST /api/undo/{token}. Nach einem Neustart gibt es kein Zurück mehr.
package undo

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/TigerKnight555/Pistonary/internal/apperr"
	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

const (
	// TTL ist großzügiger als die Anzeige der Meldung (rund 7 Sekunden).
	TTL        = time.Minute
	maxPerUser = 50
	header     = "X-Undo-Token"
)

var errGone = apperr.ConflictError{Msg: "Das lässt sich nicht mehr rückgängig machen."}

type keepKey struct{}

// KeepsFiles meldet, ob beim Löschen die Dateien liegen bleiben sollen; sie
// werden entfernt, sobald "Rückgängig" nicht mehr möglich ist.
func KeepsFiles(ctx context.Context) bool {
	keep, _ := ctx.Value(keepKey{}).(bool)
	return keep
}

type link struct{ table, column string }

type kind struct {
	table    string
	children []link // werden mit gelöscht (ON DELETE CASCADE bzw. im Code)
	refs     []link // werden auf NULL gesetzt (ON DELETE SET NULL)
}

var kinds = map[string]kind{
	"refuelings": {table: "refuelings"},
	"visits": {table: "visits", children: []link{
		{"visit_items", "visit_id"}, {"visit_parts", "visit_id"}, {"attachments", "visit_id"}}},
	"todos":     {table: "todos"},
	"events":    {table: "events"},
	"expenses":  {table: "expenses"},
	"shopping":  {table: "shopping_items"},
	"tires":     {table: "tire_sets", refs: []link{{"visit_items", "tire_set_id"}}},
	"equipment": {table: "car_equipment"},
	"catalog":   {table: "catalog_parts", children: []link{{"catalog_part_numbers", "part_id"}}},
}

var (
	onePath  = regexp.MustCompile(`^/api/(refuelings|visits|todos|events|expenses|shopping|tires|equipment|catalog)/([0-9]+)$`)
	donePath = regexp.MustCompile(`^/api/cars/([0-9]+)/shopping/done$`)
)

type row struct {
	cols []string
	vals []any
}

func (r row) get(col string) any {
	for i, c := range r.cols {
		if c == col {
			return r.vals[i]
		}
	}
	return nil
}

type item struct {
	row      row
	children map[link][]row
	refs     map[link][]int64
}

type snapshot struct {
	kind    kind
	carID   int64
	owner   int64
	created string // Fahrzeug: schützt vor einer wiederverwendeten ID
	items   []item
}

type entry struct {
	userID int64
	snap   *snapshot
	timer  *time.Timer
	at     time.Time
}

type Store struct {
	db    *sql.DB
	files uploads.Dir

	mu      sync.Mutex
	entries map[string]*entry
}

func NewStore(db *sql.DB, files uploads.Dir) *Store {
	return &Store{db: db, files: files, entries: map[string]*entry{}}
}

func (s *Store) rows(ctx context.Context, query string, args ...any) ([]row, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []row
	for rows.Next() {
		vals, refs := make([]any, len(cols)), make([]any, len(cols))
		for i := range vals {
			refs[i] = &vals[i]
		}
		if err := rows.Scan(refs...); err != nil {
			return nil, err
		}
		out = append(out, row{cols, vals})
	}
	return out, rows.Err()
}

// capture liest, was die Anfrage löschen wird; nil = nichts zum Zurückholen.
// Die Berechtigung prüft erst der Löschaufruf selbst: nur nach dessen Erfolg
// wird der Stand aufgehoben.
func (s *Store) capture(ctx context.Context, path string) (*snapshot, error) {
	var k kind
	var where string
	var arg int64
	if m := onePath.FindStringSubmatch(path); m != nil {
		k, where = kinds[m[1]], `id = ?`
		arg, _ = strconv.ParseInt(m[2], 10, 64)
	} else if m := donePath.FindStringSubmatch(path); m != nil {
		k, where = kinds["shopping"], `car_id = ? AND done = 1`
		arg, _ = strconv.ParseInt(m[1], 10, 64)
	} else {
		return nil, nil
	}
	parents, err := s.rows(ctx, `SELECT * FROM `+k.table+` WHERE `+where+` ORDER BY id`, arg)
	if err != nil || len(parents) == 0 {
		return nil, err
	}
	snap := &snapshot{kind: k}
	snap.carID, _ = parents[0].get("car_id").(int64)
	err = s.db.QueryRowContext(ctx, `SELECT owner_id, created_at FROM cars WHERE id = ?`, snap.carID).
		Scan(&snap.owner, &snap.created)
	if err != nil {
		return nil, err
	}
	for _, p := range parents {
		it := item{row: p, children: map[link][]row{}, refs: map[link][]int64{}}
		for _, c := range k.children {
			if it.children[c], err = s.rows(ctx, `SELECT * FROM `+c.table+` WHERE `+c.column+` = ? ORDER BY id`, p.get("id")); err != nil {
				return nil, err
			}
		}
		for _, ref := range k.refs {
			found, err := s.rows(ctx, `SELECT id FROM `+ref.table+` WHERE `+ref.column+` = ?`, p.get("id"))
			if err != nil {
				return nil, err
			}
			for _, f := range found {
				id, _ := f.vals[0].(int64)
				it.refs[ref] = append(it.refs[ref], id)
			}
		}
		snap.items = append(snap.items, it)
	}
	return snap, nil
}

// register hebt den Stand auf und liefert den Schlüssel dazu.
func (s *Store) register(userID int64, snap *snapshot) string {
	token := rand.Text()
	s.mu.Lock()
	defer s.mu.Unlock()
	count, oldest := 0, ""
	for t, e := range s.entries {
		if e.userID == userID {
			count++
			if oldest == "" || e.at.Before(s.entries[oldest].at) {
				oldest = t
			}
		}
	}
	if count >= maxPerUser {
		s.entries[oldest].timer.Stop()
		go s.drop(s.entries[oldest].snap)
		delete(s.entries, oldest)
	}
	s.entries[token] = &entry{userID: userID, snap: snap, at: time.Now(),
		timer: time.AfterFunc(TTL, func() { s.expire(token) })}
	return token
}

// Flush beendet alle offenen Fristen sofort.
func (s *Store) Flush() {
	s.mu.Lock()
	entries := s.entries
	s.entries = map[string]*entry{}
	s.mu.Unlock()
	for _, e := range entries {
		e.timer.Stop()
		s.drop(e.snap)
	}
}

func (s *Store) take(token string, userID int64) *snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[token]
	if e == nil || e.userID != userID {
		return nil
	}
	e.timer.Stop()
	delete(s.entries, token)
	return e.snap
}

func (s *Store) expire(token string) {
	s.mu.Lock()
	e := s.entries[token]
	delete(s.entries, token)
	s.mu.Unlock()
	if e != nil {
		s.drop(e.snap)
	}
}

// drop entfernt die Dateien, die jetzt niemand mehr zurückholen kann.
func (s *Store) drop(snap *snapshot) {
	var names []string
	for _, it := range snap.items {
		for c, rows := range it.children {
			if c.table != "attachments" {
				continue
			}
			for _, r := range rows {
				if name, ok := r.get("file_name").(string); ok {
					names = append(names, name)
				}
			}
		}
	}
	s.files.Remove(names...)
}

// insert legt eine Zeile wieder an, mit ihrer alten ID, sofern diese frei ist.
func insert(ctx context.Context, tx *sql.Tx, table string, r row, override map[string]any) (int64, error) {
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+table+` WHERE id = ?)`, r.get("id")).Scan(&taken); err != nil {
		return 0, err
	}
	var cols []string
	var args []any
	for i, c := range r.cols {
		if c == "id" && taken {
			continue
		}
		v := r.vals[i]
		if o, ok := override[c]; ok {
			v = o
		}
		cols, args = append(cols, c), append(args, v)
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO `+table+`(`+strings.Join(cols, ", ")+`) VALUES(?`+
		strings.Repeat(", ?", len(cols)-1)+`)`, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

// Restore legt das Gelöschte wieder an. Jeder Schlüssel gilt nur einmal.
func (s *Store) Restore(ctx context.Context, userID int64, token string) error {
	snap := s.take(token, userID)
	if snap == nil {
		return errGone
	}
	err := s.restore(ctx, userID, snap)
	if err != nil {
		s.drop(snap)
	}
	return err
}

func (s *Store) restore(ctx context.Context, userID int64, snap *snapshot) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner int64
	var created string
	err = tx.QueryRowContext(ctx, `SELECT owner_id, created_at FROM cars WHERE id = ?`, snap.carID).Scan(&owner, &created)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (owner != userID || owner != snap.owner || created != snap.created) {
		return errGone
	}
	if err != nil {
		return err
	}
	// Scheitert eine Zeile an einem inzwischen gelöschten Verweis, bleibt alles
	// beim Alten.
	failed := func(err error) error {
		log.Printf("Rückgängig: %v", err)
		return errGone
	}
	for _, it := range snap.items {
		id, err := insert(ctx, tx, snap.kind.table, it.row, nil)
		if err != nil {
			return failed(err)
		}
		for _, c := range snap.kind.children {
			for _, child := range it.children[c] {
				if _, err := insert(ctx, tx, c.table, child, map[string]any{c.column: id}); err != nil {
					return failed(err)
				}
			}
		}
		for ref, ids := range it.refs {
			for _, rid := range ids {
				if _, err := tx.ExecContext(ctx, `UPDATE `+ref.table+` SET `+ref.column+` = ? WHERE id = ? AND `+
					ref.column+` IS NULL`, id, rid); err != nil {
					return failed(err)
				}
			}
		}
	}
	return tx.Commit()
}

type recorder struct {
	http.ResponseWriter
	done func(status int)
}

func (r *recorder) WriteHeader(status int) {
	r.done(status)
	r.ResponseWriter.WriteHeader(status)
}

// Wrap ergänzt require: Löschaufrufe hinter der Anmeldung werden umkehrbar.
func (s *Store) Wrap(require func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodDelete {
				next.ServeHTTP(w, r)
				return
			}
			snap, err := s.capture(r.Context(), r.URL.Path)
			if err != nil {
				httpx.WriteAppError(w, err)
				return
			}
			if snap == nil {
				next.ServeHTTP(w, r)
				return
			}
			u, _ := auth.UserFrom(r.Context())
			rec := &recorder{ResponseWriter: w, done: func(status int) {
				if status == http.StatusNoContent {
					w.Header().Set(header, s.register(u.ID, snap))
				}
			}}
			next.ServeHTTP(rec, r.WithContext(context.WithValue(r.Context(), keepKey{}, true)))
		}))
	}
}

// Routes registriert POST /api/undo/{token}.
func (s *Store) Routes(mux *http.ServeMux, require func(http.Handler) http.Handler) {
	mux.Handle("POST /api/undo/{token}", require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		if err := s.Restore(r.Context(), u.ID, r.PathValue("token")); err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})))
}
