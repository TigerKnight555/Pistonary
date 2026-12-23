package backup

import (
	"context"
	"slices"
	"testing"
	"time"
)

func berlin(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestNext(t *testing.T) {
	loc := berlin(t)
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	ptr := func(s string) *time.Time { v := at(s).UTC(); return &v }
	on := defaultSettings()
	for _, c := range []struct {
		name, started, now string
		res                Result
		want               string
	}{
		{"erster Start", "2026-06-01 12:00", "2026-06-01 12:00", Result{}, "2026-06-01 12:03"},
		{"normal", "2026-06-01 00:00", "2026-06-01 12:00", Result{LastSuccess: ptr("2026-06-01 02:30")}, "2026-06-02 02:30"},
		{"nachholen nach Ausfall", "2026-06-05 10:00", "2026-06-05 10:00", Result{LastSuccess: ptr("2026-06-01 02:30")}, "2026-06-05 10:03"},
		{"um 02:30 aus, unter 26 h", "2026-06-02 03:40", "2026-06-02 03:40", Result{LastSuccess: ptr("2026-06-01 02:30")}, "2026-06-02 03:43"},
		{"Wiederholung", "2026-06-01 00:00", "2026-06-02 02:31", Result{LastAttempt: ptr("2026-06-02 02:30"), Error: "x", Failures: 1, FailDay: "2026-06-02"}, "2026-06-02 03:30"},
		{"dreimal gescheitert", "2026-06-01 00:00", "2026-06-02 05:00", Result{LastAttempt: ptr("2026-06-02 04:30"), Error: "x", Failures: 3, FailDay: "2026-06-02"}, "2026-06-03 02:30"},
		{"Folgetag", "2026-06-01 00:00", "2026-06-03 02:31", Result{LastAttempt: ptr("2026-06-02 04:30"), Error: "x", Failures: 3, FailDay: "2026-06-02"}, "2026-06-03 02:30"},
		{"Erfolg in der Zukunft", "2026-06-01 00:00", "2026-06-01 12:00", Result{LastSuccess: ptr("2030-06-01 02:30")}, "2026-06-01 00:03"},
		{"Fehlversuch in der Zukunft", "2026-06-01 00:00", "2026-06-01 12:00", Result{LastSuccess: ptr("2026-06-01 02:30"), LastAttempt: ptr("2030-06-01 02:30"), Error: "x", Failures: 3, FailDay: "2030-06-01"}, "2026-06-02 02:30"},
		{"Uhr beim Start vor", "2030-06-01 00:00", "2026-06-01 12:00", Result{}, "2026-06-01 12:00"},
		{"Sommerzeit: 02:30 fehlt", "2027-03-27 00:00", "2027-03-27 12:00", Result{LastSuccess: ptr("2027-03-27 02:30")}, "2027-03-28 03:30"},
		{"nach der Lücke", "2027-03-27 00:00", "2027-03-28 12:00", Result{LastSuccess: ptr("2027-03-28 03:30")}, "2027-03-29 02:30"},
	} {
		s := &Service{Location: loc, Now: func() time.Time { return at(c.now) }, started: at(c.started)}
		if got := s.next(on, c.res); !got.Equal(at(c.want)) {
			t.Errorf("%s: %s, erwartet %s", c.name, got.In(loc), c.want)
		}
	}
	s := &Service{Location: loc, Now: time.Now, started: time.Now()}
	if !s.next(Settings{Time: "02:30", Keep: 1}, Result{}).IsZero() {
		t.Error("abgeschaltet, aber geplant")
	}
}

// Winterzeit: 02:30 gibt es zweimal, gesichert wird einmal.
func TestOccurrenceAutumn(t *testing.T) {
	loc := berlin(t)
	first := occurrence(time.Date(2026, 10, 24, 12, 0, 0, 0, loc), 2, 30, loc)
	second := occurrence(first, 2, 30, loc)
	if first.Day() != 25 || second.Day() != 26 {
		t.Fatalf("%s, %s", first, second)
	}
}

// simulate lässt den Zeitplan mit einer falschen Uhr bis end laufen und liefert
// die Zeitpunkte aller Läufe.
func simulate(t *testing.T, e *env, start, end time.Time) []string {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	clock := start
	e.s.Now = func() time.Time { return clock }
	e.s.Location, e.s.started = start.Location(), start
	var runs []string
	record := func() {
		_, res, err := e.s.store.load(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if res.LastAttempt != nil {
			v := res.LastAttempt.In(start.Location()).Format("02. 15:04")
			if len(runs) == 0 || runs[len(runs)-1] != v {
				runs = append(runs, v)
			}
		}
	}
	after = func(d time.Duration) <-chan time.Time {
		record()
		clock = clock.Add(d)
		if clock.After(end) {
			cancel()
		}
		c := make(chan time.Time, 1)
		c <- clock
		return c
	}
	defer func() { after = time.After }()
	e.s.Schedule(ctx)
	return runs
}

func TestScheduleDailyAcrossDST(t *testing.T) {
	loc := berlin(t)
	e := newEnv(t, "Alt", "")
	got := simulate(t, e, time.Date(2026, 10, 24, 12, 0, 0, 0, loc), time.Date(2026, 10, 27, 12, 0, 0, 0, loc))
	// Nachholen nach dem Start, dann täglich genau einmal.
	want := []string{"24. 12:03", "25. 02:30", "26. 02:30", "27. 02:30"}
	if !slices.Equal(got, want) {
		t.Fatalf("Läufe: %v", got)
	}
}

func TestScheduleRetries(t *testing.T) {
	loc := berlin(t)
	e := newEnv(t, "Alt", "")
	e.write("backups", "Datei statt Ordner")
	got := simulate(t, e, time.Date(2026, 6, 1, 1, 0, 0, 0, loc), time.Date(2026, 6, 2, 12, 0, 0, 0, loc))
	want := []string{"01. 01:03", "01. 02:03", "01. 03:03", "02. 02:30", "02. 03:30", "02. 04:30"}
	if !slices.Equal(got, want) {
		t.Fatalf("Läufe: %v", got)
	}
}

func TestScheduleReactsToSettingsAndStops(t *testing.T) {
	e := newEnv(t, "Alt", "")
	if err := e.s.SaveSettings(context.Background(), Settings{Time: "02:30", Keep: 3}); err != nil {
		t.Fatal(err)
	}
	e.s.started = time.Now().Add(-time.Hour)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.s.Schedule(ctx); close(done) }()
	time.Sleep(50 * time.Millisecond)
	if err := e.s.SaveSettings(context.Background(), Settings{Enabled: true, Time: "02:30", Keep: 3}); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for e.status().LastSuccess == nil {
		if time.Now().After(deadline) {
			t.Fatal("keine Sicherung nach geänderter Einstellung")
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Zeitplan stoppt nicht")
	}
}
