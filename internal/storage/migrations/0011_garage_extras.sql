-- Phase 7 "Garage-Extras": Reifensätze, Ausstattung, Fahrzeugwert, FIN.
CREATE TABLE tire_sets (
	id         INTEGER PRIMARY KEY,
	car_id     INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	name       TEXT NOT NULL,
	season     TEXT NOT NULL CHECK (season IN ('summer', 'winter', 'allseason')),
	size       TEXT NOT NULL DEFAULT '',
	brand      TEXT NOT NULL DEFAULT '',
	dot        TEXT NOT NULL DEFAULT '', -- WWJJ (Herstellwoche) oder leer
	tread_mm   REAL CHECK (tread_mm >= 0),
	tread_date TEXT,
	storage    TEXT NOT NULL DEFAULT '',
	km_before  REAL CHECK (km_before >= 0),
	notes      TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_tire_sets_car ON tire_sets(car_id);

ALTER TABLE visit_items ADD COLUMN tire_set_id INTEGER REFERENCES tire_sets(id) ON DELETE SET NULL;
CREATE INDEX idx_visit_items_tire_set ON visit_items(tire_set_id);

CREATE TABLE car_equipment (
	id         INTEGER PRIMARY KEY,
	car_id     INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	name       TEXT NOT NULL,
	name_key   TEXT NOT NULL, -- Kleinschreibung aus Go (NOCASE kennt keine Umlaute)
	state      TEXT NOT NULL DEFAULT 'original' CHECK (state IN ('original', 'retrofit', 'removed')),
	note       TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE UNIQUE INDEX idx_car_equipment_name ON car_equipment(car_id, name_key);

CREATE TABLE car_valuations (
	id          INTEGER PRIMARY KEY,
	car_id      INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	date        TEXT NOT NULL,
	value_cents INTEGER NOT NULL CHECK (value_cents >= 0),
	source      TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_car_valuations_car ON car_valuations(car_id);

ALTER TABLE cars ADD COLUMN vin TEXT NOT NULL DEFAULT '';
ALTER TABLE cars ADD COLUMN vin_data TEXT; -- Rohantwort der NHTSA (JSON, dokumentierte Ausnahme)
ALTER TABLE cars ADD COLUMN vin_fetched_at TEXT;
ALTER TABLE cars ADD COLUMN model_code TEXT NOT NULL DEFAULT '';
ALTER TABLE cars ADD COLUMN engine_code TEXT NOT NULL DEFAULT '';
ALTER TABLE cars ADD COLUMN color_code TEXT NOT NULL DEFAULT '';
ALTER TABLE cars ADD COLUMN color_name TEXT NOT NULL DEFAULT '';
