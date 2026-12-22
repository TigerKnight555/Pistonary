-- Vormerkungen: Arbeiten, die anstehen, aber noch nicht gemacht sind.
CREATE TABLE todos (
	id         INTEGER PRIMARY KEY,
	car_id     INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	title      TEXT NOT NULL,
	type_id    INTEGER REFERENCES maintenance_types(id) ON DELETE SET NULL, -- optionale Zuordnung
	until      TEXT, -- spätestens bis
	notes      TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_todos_car ON todos(car_id);
CREATE INDEX idx_todos_type ON todos(type_id);
