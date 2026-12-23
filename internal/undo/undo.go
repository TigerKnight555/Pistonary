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
	"github.com/TigerKnight555/Pistonary/internal/cars"
	"github.com/TigerKnight555/Pistonary/internal/httpx"
	"github.com/TigerKnight555/Pistonary/internal/uploads"
)

const (
	// TTL ist großzügiger als die Anzeige der Meldung (rund 7 Sekunden).
	TTL        = time.Minute
	restoreMax = 10 * time.Second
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

// ref ist ein Werkstattposten, der auf das Gelöschte zeigte. IDs werden neu
// vergeben, darum gehören Termin und Art dazu.
type ref struct {
	id, visitID, typeID int64
	visitCreated        string
}

type item struct {
	row      row
	children map[link][]row
	refs     map[link][]ref
}

type snapshot struct {
	kind    kind
	carID   int64
	owner   int64
	created string // Fahrzeug: schützt vor einer wiederverwendeten ID
	items   []item
	types   map[int64]customType // verwendete eigene Arten, Schlüssel ist die alte ID
}

// customType hält eine eigene Wartungsart fest: Sie kann innerhalb der Frist
// gelöscht werden.
type customType struct {
	user       int64
	created    string
	label, grp string
	km, months sql.NullInt64
}

// keepType merkt sich die eigene Art, auf die die Zeile verweist.
func (s *Store) keepType(ctx context.Context, snap *snapshot, r row) error {
	id, ok := r.get("type_id").(int64)
	if !ok {
		return nil
	}
	var t customType
	err := s.db.QueryRowContext(ctx, `SELECT user_id, created_at, label, grp, interval_km, interval_months
		FROM maintenance_types WHERE id = ? AND user_id IS NOT NULL`, id).
		Scan(&t.user, &t.created, &t.label, &t.grp, &t.km, &t.months)
	if errors.Is(err, sql.ErrNoRows) {
		return nil // Standardart
	}
	if err != nil {
		return err
	}
	snap.types[id] = t
	return nil
}

// restoreTypes legt inzwischen gelöschte Arten für den Besitzer wieder an und
// liefert alte -> neue ID.
func restoreTypes(ctx context.Context, tx *sql.Tx, snap *snapshot) (map[int64]int64, error) {
	ids := map[int64]int64{}
	for id, t := range snap.types {
		var found bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM maintenance_types WHERE id = ? AND user_id = ? AND created_at = ?)`,
			id, t.user, t.created).Scan(&found); err != nil {
			return nil, err
		}
		if found {
			continue
		}
		new, err := cars.RestoreType(ctx, tx, snap.carID, snap.owner, t.label, t.grp, t.km, t.months)
		if err != nil {
			return nil, err
		}
		ids[id] = new
	}
	return ids, nil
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
	done    map[string]restored

	restoring sync.Mutex // eine Wiederholung wartet auf den laufenden Versuch
}

// restored merkt sich Eingelöstes: ging die Antwort verloren, ist die
// Wiederholung ebenfalls ein Erfolg.
type restored struct {
	userID int64
	until  time.Time
}

func NewStore(db *sql.DB, files uploads.Dir) *Store {
	return &Store{db: db, files: files, entries: map[string]*entry{}, done: map[string]restored{}}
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
	snap := &snapshot{kind: k, types: map[int64]customType{}}
	snap.carID, _ = parents[0].get("car_id").(int64)
	err = s.db.QueryRowContext(ctx, `SELECT owner_id, created_at FROM cars WHERE id = ?`, snap.carID).
		Scan(&snap.owner, &snap.created)
	if err != nil {
		return nil, err
	}
	for _, p := range parents {
		it := item{row: p, children: map[link][]row{}, refs: map[link][]ref{}}
		for _, c := range k.children {
			if it.children[c], err = s.rows(ctx, `SELECT * FROM `+c.table+` WHERE `+c.column+` = ? ORDER BY id`, p.get("id")); err != nil {
				return nil, err
			}
		}
		for _, l := range k.refs {
			found, err := s.rows(ctx, `SELECT r.id, r.visit_id, r.type_id, v.created_at FROM `+l.table+` r
				JOIN visits v ON v.id = r.visit_id WHERE r.`+l.column+` = ?`, p.get("id"))
			if err != nil {
				return nil, err
			}
			for _, f := range found {
				var x ref
				x.id, _ = f.vals[0].(int64)
				x.visitID, _ = f.vals[1].(int64)
				x.typeID, _ = f.vals[2].(int64)
				x.visitCreated, _ = f.vals[3].(string)
				it.refs[l] = append(it.refs[l], x)
			}
		}
		rows := []row{p}
		for _, children := range it.children {
			rows = append(rows, children...)
		}
		for _, r := range rows {
			if err := s.keepType(ctx, snap, r); err != nil {
				return nil, err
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

func (s *Store) take(token string, userID int64) *entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	e := s.entries[token]
	if e == nil || e.userID != userID {
		return nil
	}
	e.timer.Stop()
	delete(s.entries, token)
	return e
}

// putBack legt einen gescheiterten Versuch mit der restlichen Frist zurück.
func (s *Store) putBack(token string, e *entry) {
	left := TTL - time.Since(e.at)
	if left <= 0 {
		s.drop(e.snap)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	e.timer = time.AfterFunc(left, func() { s.expire(token) })
	s.entries[token] = e
}

func (s *Store) redeemed(token string, userID int64) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	for t, r := range s.done {
		if now.After(r.until) {
			delete(s.done, t)
		}
	}
	return s.done[token].userID == userID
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

var errMissing = apperr.ConflictError{Msg: "Ein zugehöriger Eintrag wurde inzwischen gelöscht."}

// dropMissing leert Verweise, deren Ziel inzwischen gelöscht wurde. Fehlt ein
// Pflichtverweis, geht die Zeile nicht zurück.
func dropMissing(ctx context.Context, tx *sql.Tx, table string, r row, override map[string]any) error {
	type fk struct {
		column, parent, key string
		notNull             bool
	}
	rows, err := tx.QueryContext(ctx, `SELECT f."from", f."table", COALESCE(f."to", 'id'), c."notnull"
		FROM pragma_foreign_key_list(?) f JOIN pragma_table_info(?) c ON c.name = f."from"`, table, table)
	if err != nil {
		return err
	}
	defer rows.Close()
	var fks []fk
	for rows.Next() {
		var f fk
		if err := rows.Scan(&f.column, &f.parent, &f.key, &f.notNull); err != nil {
			return err
		}
		fks = append(fks, f)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, f := range fks {
		v, ok := override[f.column]
		if !ok {
			v = r.get(f.column)
		}
		if v == nil {
			continue
		}
		var found bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+f.parent+` WHERE `+f.key+` = ?)`, v).Scan(&found); err != nil {
			return err
		}
		switch {
		case found:
		case f.notNull:
			return errMissing
		default:
			override[f.column] = nil
		}
	}
	return nil
}

// insert legt eine Zeile wieder an, mit ihrer alten ID, sofern diese frei ist.
func insert(ctx context.Context, tx *sql.Tx, table string, r row, override map[string]any) (int64, error) {
	var taken bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM `+table+` WHERE id = ?)`, r.get("id")).Scan(&taken); err != nil {
		return 0, err
	}
	if override == nil {
		override = map[string]any{}
	}
	if err := dropMissing(ctx, tx, table, r, override); err != nil {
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

// Restore legt das Gelöschte wieder an. Der Eintrag bleibt liegen, bis das
// gelungen ist oder endgültig nicht mehr geht; ein abgebrochener Aufruf zählt
// nicht.
func (s *Store) Restore(ctx context.Context, userID int64, token string) error {
	s.restoring.Lock()
	defer s.restoring.Unlock()
	if s.redeemed(token, userID) {
		return nil
	}
	e := s.take(token, userID)
	if e == nil {
		return errGone
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), restoreMax)
	defer cancel()
	err := s.restore(ctx, userID, e.snap)
	switch {
	case err == nil:
		s.mu.Lock()
		s.done[token] = restored{userID, time.Now().Add(TTL)}
		s.mu.Unlock()
	case errors.Is(err, errGone):
		s.drop(e.snap)
	default:
		s.putBack(token, e)
		if strings.Contains(err.Error(), "constraint") {
			log.Printf("Rückgängig: %v", err)
			return apperr.ConflictError{Msg: "Inzwischen gibt es einen gleichen Eintrag."}
		}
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
	var access bool
	// Wer den Zugriff inzwischen verloren hat, holt nichts mehr zurück.
	err = tx.QueryRowContext(ctx, `SELECT owner_id, created_at, owner_id = ?1
		OR EXISTS(SELECT 1 FROM car_shares WHERE car_id = cars.id AND user_id = ?1) FROM cars WHERE id = ?2`,
		userID, snap.carID).Scan(&owner, &created, &access)
	if errors.Is(err, sql.ErrNoRows) || err == nil && (!access || owner != snap.owner || created != snap.created) {
		return errGone
	}
	if err != nil {
		return err
	}
	types, err := restoreTypes(ctx, tx, snap)
	if err != nil {
		return err
	}
	retype := func(r row, override map[string]any) map[string]any {
		if old, ok := r.get("type_id").(int64); ok && types[old] != 0 {
			override["type_id"] = types[old]
		}
		return override
	}
	for _, it := range snap.items {
		id, err := insert(ctx, tx, snap.kind.table, it.row, retype(it.row, map[string]any{}))
		if err != nil {
			return err
		}
		for _, c := range snap.kind.children {
			for _, child := range it.children[c] {
				if _, err := insert(ctx, tx, c.table, child, retype(child, map[string]any{c.column: id})); err != nil {
					return err
				}
			}
		}
		for l, refs := range it.refs {
			for _, x := range refs {
				if _, err := tx.ExecContext(ctx, `UPDATE `+l.table+` SET `+l.column+` = ? WHERE id = ? AND `+l.column+` IS NULL
					AND visit_id = ? AND type_id = ?
					AND EXISTS(SELECT 1 FROM visits WHERE id = ? AND car_id = ? AND created_at = ?)`,
					id, x.id, x.visitID, x.typeID, x.visitID, snap.carID, x.visitCreated); err != nil {
					return err
				}
			}
		}
	}
	// Das Zurückgeholte kann Arten ehemaliger Mitbenutzer verwenden.
	if err := cars.AdoptTypes(ctx, tx, snap.carID); err != nil {
		return err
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
func (s *Store) Routes(mux httpx.Router, require func(http.Handler) http.Handler) {
	mux.Handle("POST /api/undo/{token}", require(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := auth.UserFrom(r.Context())
		if err := s.Restore(r.Context(), u.ID, r.PathValue("token")); err != nil {
			httpx.WriteAppError(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})))
}
