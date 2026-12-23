package backup

import (
	"context"
	"testing"

	"github.com/TigerKnight555/Pistonary/internal/storage/storagetest"
)

// Kalender-Adressen kommen nicht zurück, Erinnerungen übernehmen den Stand still.
func TestAfterRestore(t *testing.T) {
	db := storagetest.Open(t)
	for _, q := range []string{
		`INSERT INTO users(id, name, email, password_hash) VALUES(1, 'a', 'a@example.org', 'x')`,
		`INSERT INTO calendar_feeds(user_id, token_hash) VALUES(1, 'h')`,
		`INSERT INTO discord_reminders(user_id, webhook_url) VALUES(1, 'u')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := afterRestore(context.Background(), db.DB); err != nil {
		t.Fatal(err)
	}
	var feeds, rebaseline int
	err := db.QueryRow(`SELECT (SELECT COUNT(*) FROM calendar_feeds), (SELECT rebaseline FROM discord_reminders)`).
		Scan(&feeds, &rebaseline)
	if err != nil || feeds != 0 || rebaseline != 1 {
		t.Fatalf("%d %d %v", feeds, rebaseline, err)
	}
}
