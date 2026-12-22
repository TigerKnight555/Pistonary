package importv1

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"github.com/TigerKnight555/Pistonary/internal/auth"
	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

const v1Schema = `
CREATE TABLE users (id INTEGER PRIMARY KEY, email TEXT, name TEXT, password TEXT, selectedCarId INTEGER, created_at datetime, updated_at datetime);
CREATE TABLE car (id INTEGER PRIMARY KEY, manufacturer TEXT, model TEXT, year INTEGER, power INTEGER, transmission TEXT, licensePlate TEXT, fuel TEXT, userId INTEGER, image TEXT, engineSize INTEGER, notes TEXT, mileage INTEGER, additionalInfo TEXT, created_at datetime, updated_at datetime, useStandardIntervals boolean, maintenanceCategories TEXT, useIndividualIntervals boolean, powerUnit TEXT, mileageUnit TEXT, taxCosts REAL, insuranceCosts REAL);
`

func hash(t *testing.T, pw string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	// v1 (bcryptjs) schreibt $2b$.
	return "$2b$" + strings.TrimPrefix(string(h), "$2a$")
}

func openSQLite(t *testing.T, path string) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// newV1 legt eine v1-Datenbank mit zwei Benutzern und drei Fahrzeugen an.
func newV1(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "v1.sqlite")
	src := openSQLite(t, path)
	h := hash(t, "geheim123")
	stmts := []struct {
		q    string
		args []any
	}{
		{v1Schema, nil},
		{`INSERT INTO users(id,email,name,password) VALUES(1,' Anna@Example.org ','Anna',?)`, []any{h}},
		{`INSERT INTO users(id,email,name,password) VALUES(2,'bob@example.org',NULL,?)`, []any{h}},
		{`INSERT INTO car(id,manufacturer,model,year,power,transmission,licensePlate,fuel,userId,image,engineSize,notes,mileage,powerUnit,mileageUnit,taxCosts,insuranceCosts)
		  VALUES(10,'VW','Golf',2015,110,'Manuell','AB-CD 123','Diesel',1,'',1968,'Erstwagen',123456,'kW','mi',123.45,456.78)`, nil},
		{`INSERT INTO car(id,manufacturer,model,userId) VALUES(11,'Opel','Corsa',2)`, nil},
		{`INSERT INTO car(id,manufacturer,model,userId,fuel,transmission,image) VALUES(12,'Tesla','Model 3',1,'Strom','Hologramm','QUJD')`, nil},
	}
	for _, s := range stmts {
		if _, err := src.Exec(s.q, s.args...); err != nil {
			t.Fatal(err)
		}
	}
	src.Close()
	return path
}

func count(t *testing.T, db *sql.DB, table string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestRunImportsUsersAndCars(t *testing.T) {
	dst := storagetest.Open(t)
	rep, err := Run(context.Background(), dst.DB, testFiles(t), newV1(t), false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.UsersCreated != 2 || rep.UsersLinked != 0 || rep.CarsImported != 3 || rep.CarsSkipped != 0 {
		t.Fatalf("Report: %+v", rep)
	}

	var name, email string
	var admin int
	dst.QueryRow(`SELECT name, email, is_admin FROM users WHERE email = 'anna@example.org'`).Scan(&name, &email, &admin)
	if name != "Anna" || admin != 1 {
		t.Errorf("Anna: name=%q admin=%d", name, admin)
	}
	dst.QueryRow(`SELECT name, is_admin FROM users WHERE email = 'bob@example.org'`).Scan(&name, &admin)
	if name != "bob" || admin != 0 {
		t.Errorf("Bob: name=%q admin=%d", name, admin)
	}

	var mfr, unit, odo, fuel, trans, plate, notes string
	var year, ps, ccm, tax, ins int64
	var km float64
	err = dst.QueryRow(`SELECT manufacturer, power_unit, odo_unit, fuel, transmission, plate, notes, year, power_ps, engine_ccm, mileage_km, tax_cents, insurance_cents
		FROM cars WHERE manufacturer = 'VW'`).Scan(&mfr, &unit, &odo, &fuel, &trans, &plate, &notes, &year, &ps, &ccm, &km, &tax, &ins)
	if err != nil {
		t.Fatal(err)
	}
	if unit != "kW" || odo != "mi" || fuel != "Diesel" || trans != "Manuell" || plate != "AB-CD 123" || notes != "Erstwagen" ||
		year != 2015 || ps != 110 || ccm != 1968 || km != 123456 || tax != 12345 || ins != 45678 {
		t.Errorf("VW falsch: %s %s %s %s %s %d %d", unit, odo, fuel, trans, plate, tax, ins)
	}

	// NULL bleibt NULL, Defaults greifen.
	var y, p, c, tx, in, k sql.NullFloat64
	err = dst.QueryRow(`SELECT year, power_ps, engine_ccm, tax_cents, insurance_cents, mileage_km FROM cars WHERE manufacturer = 'Opel'`).
		Scan(&y, &p, &c, &tx, &in, &k)
	if err != nil {
		t.Fatal(err)
	}
	if y.Valid || p.Valid || c.Valid || tx.Valid || in.Valid || k.Valid {
		t.Errorf("NULL-Felder wurden nicht NULL")
	}
	dst.QueryRow(`SELECT power_unit, odo_unit FROM cars WHERE manufacturer = 'Opel'`).Scan(&unit, &odo)
	if unit != "PS" || odo != "km" {
		t.Errorf("Defaults: %s %s", unit, odo)
	}
	if n := count(t, dst.DB, "import_map"); n != 5 {
		t.Errorf("import_map: %d", n)
	}
}

func TestUnknownFuelAndImageWarn(t *testing.T) {
	dst := storagetest.Open(t)
	rep, err := Run(context.Background(), dst.DB, testFiles(t), newV1(t), false)
	if err != nil {
		t.Fatal(err)
	}
	var fuel, trans string
	dst.QueryRow(`SELECT fuel, transmission FROM cars WHERE manufacturer = 'Tesla'`).Scan(&fuel, &trans)
	if fuel != "" || trans != "" {
		t.Errorf("fuel=%q transmission=%q", fuel, trans)
	}
	all := strings.Join(rep.Warnings, "\n")
	for _, want := range []string{"Strom", "Hologramm", "Fahrzeugbild"} {
		if !strings.Contains(all, want) {
			t.Errorf("Warnung mit %q fehlt:\n%s", want, all)
		}
	}
}

func TestLinksExistingUserCaseInsensitive(t *testing.T) {
	dst := storagetest.Open(t)
	if _, err := auth.NewStore(dst.DB).Register(context.Background(), "Anna Neu", "ANNA@example.org", "passwort123"); err != nil {
		t.Fatal(err)
	}
	rep, err := Run(context.Background(), dst.DB, testFiles(t), newV1(t), false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.UsersLinked != 1 || rep.UsersCreated != 1 {
		t.Fatalf("Report: %+v", rep)
	}
	if n := count(t, dst.DB, "users"); n != 2 {
		t.Errorf("users: %d", n)
	}
	var n, admin int
	dst.QueryRow(`SELECT COUNT(*) FROM cars c JOIN users u ON u.id = c.owner_id WHERE u.email = 'anna@example.org'`).Scan(&n)
	if n != 2 {
		t.Errorf("Autos bei Anna: %d", n)
	}
	// v2 hatte schon einen Benutzer: Bob wird kein Admin, Annas Passwort bleibt.
	dst.QueryRow(`SELECT is_admin FROM users WHERE email = 'bob@example.org'`).Scan(&admin)
	if admin != 0 {
		t.Error("Bob darf nicht Admin werden")
	}
	if _, err := auth.NewStore(dst.DB).Authenticate(context.Background(), "anna@example.org", "passwort123"); err != nil {
		t.Errorf("Passwort des vorhandenen Kontos geändert: %v", err)
	}
}

func TestSecondRunIsIdempotent(t *testing.T) {
	dst := storagetest.Open(t)
	path := newV1(t)
	if _, err := Run(context.Background(), dst.DB, testFiles(t), path, false); err != nil {
		t.Fatal(err)
	}
	rep, err := Run(context.Background(), dst.DB, testFiles(t), path, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.UsersCreated != 0 || rep.UsersLinked != 0 || rep.CarsImported != 0 || rep.CarsSkipped != 3 {
		t.Fatalf("Report: %+v", rep)
	}
	if count(t, dst.DB, "users") != 2 || count(t, dst.DB, "cars") != 3 {
		t.Error("Doppelungen entstanden")
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	dst := storagetest.Open(t)
	rep, err := Run(context.Background(), dst.DB, testFiles(t), newV1(t), true)
	if err != nil {
		t.Fatal(err)
	}
	if rep.UsersCreated != 2 || rep.CarsImported != 3 {
		t.Fatalf("Report: %+v", rep)
	}
	for _, tbl := range []string{"users", "cars", "import_map"} {
		if n := count(t, dst.DB, tbl); n != 0 {
			t.Errorf("%s: %d Zeilen nach Probelauf", tbl, n)
		}
	}
}

func TestCarWithoutUserIsSkipped(t *testing.T) {
	dst := storagetest.Open(t)
	path := newV1(t)
	src := openSQLite(t, path)
	if _, err := src.Exec(`INSERT INTO car(id,manufacturer,model,userId) VALUES(13,'Ford','Ka',99)`); err != nil {
		t.Fatal(err)
	}
	src.Close()
	rep, err := Run(context.Background(), dst.DB, testFiles(t), path, false)
	if err != nil {
		t.Fatal(err)
	}
	if rep.CarsImported != 3 || rep.CarsSkipped != 1 || len(rep.Warnings) == 0 {
		t.Fatalf("Report: %+v", rep)
	}
	if !strings.Contains(strings.Join(rep.Warnings, "\n"), "Ford") {
		t.Errorf("Warnung nennt das Fahrzeug nicht: %v", rep.Warnings)
	}
}

func TestImportedUserCanLoginWithV1Password(t *testing.T) {
	dst := storagetest.Open(t)
	if _, err := Run(context.Background(), dst.DB, testFiles(t), newV1(t), false); err != nil {
		t.Fatal(err)
	}
	u, err := auth.NewStore(dst.DB).Authenticate(context.Background(), "anna@example.org", "geheim123")
	if err != nil {
		t.Fatal(err)
	}
	if !u.IsAdmin {
		t.Error("erster Benutzer sollte Admin sein")
	}
}

func TestMissingTablesFailClearly(t *testing.T) {
	dst := storagetest.Open(t)
	path := filepath.Join(t.TempDir(), "leer.sqlite")
	src := openSQLite(t, path)
	if _, err := src.Exec(`CREATE TABLE foo (id INTEGER)`); err != nil {
		t.Fatal(err)
	}
	src.Close()
	_, err := Run(context.Background(), dst.DB, testFiles(t), path, false)
	if err == nil || !strings.Contains(err.Error(), "users") {
		t.Fatalf("Fehler: %v", err)
	}
	if _, err := Run(context.Background(), dst.DB, testFiles(t), filepath.Join(t.TempDir(), "gibts-nicht.sqlite"), false); err == nil {
		t.Fatal("fehlende Datei muss Fehler liefern")
	}
}
