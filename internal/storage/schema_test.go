package storage

import (
	"context"
	"maps"
	"path/filepath"
	"testing"
)

func TestNormalizeSQL(t *testing.T) {
	for in, want := range map[string]string{
		"CREATE TABLE t (\r\n\ta TEXT, -- Kommentar\n\tb INT)": "CREATE TABLE t ( a TEXT, b INT)",
		"a /* x\ny */ b":     "a b",
		"DEFAULT '--  x'  )": "DEFAULT '--  x' )",
		"[a  b]  \"c  d\"":   "[a  b] \"c  d\"",
		"a -- Ende":          "a",
		"a /* offen":         "a",
		"'offen  ":           "'offen  ",
	} {
		if got := normalizeSQL(in); got != want {
			t.Errorf("%q: %q, erwartet %q", in, got, want)
		}
	}
}

func TestSchemaAt(t *testing.T) {
	ctx := context.Background()
	db, err := Open(filepath.Join(t.TempDir(), "x.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	have, err := Objects(ctx, db.DB)
	if err != nil {
		t.Fatal(err)
	}
	want, applied, err := SchemaAt(ctx, LatestVersion())
	if err != nil || !maps.Equal(have, want) || applied[len(applied)-1] != LatestVersion() {
		t.Fatalf("%v\n%v\n%v %v", have, want, applied, err)
	}
	old, applied, err := SchemaAt(ctx, 5)
	if err != nil || len(applied) != 5 || old["table refuelings"] == "" || old["table visits"] != "" {
		t.Fatalf("Stand 5: %v %v %v", old, applied, err)
	}
}
