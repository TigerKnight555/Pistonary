package backup

import (
	"errors"
	"io/fs"
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestSecondError(t *testing.T) {
	off := &fs.PathError{Op: "open", Path: "/backup2/nas/geheim.zip", Err: syscall.ENODEV}
	if got := secondError(off); !strings.Contains(got, "nicht erreichbar") || strings.Contains(got, "backup2") {
		t.Errorf("Netzlaufwerk aus: %q", got)
	}
	if got := secondError(os.ErrPermission); !strings.Contains(got, "Schreibrechte") {
		t.Errorf("Rechte: %q", got)
	}
	if got := secondError(errors.New("x")); !strings.Contains(got, "Unerwarteter Fehler") {
		t.Errorf("sonst: %q", got)
	}
}
