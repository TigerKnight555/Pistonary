-- Wartung: Wartungsarten, Einstellungen je Fahrzeug und Termine. Fälligkeiten,
-- Summen und der aktuelle km-Stand werden nie gespeichert (internal/maint).
CREATE TABLE maintenance_types (
	id              INTEGER PRIMARY KEY,
	key             TEXT NOT NULL,
	label           TEXT NOT NULL,
	grp             TEXT NOT NULL,
	interval_km     INTEGER CHECK (interval_km > 0),
	interval_months INTEGER CHECK (interval_months > 0),
	sort_order      INTEGER NOT NULL DEFAULT 0,
	user_id         INTEGER REFERENCES users(id) ON DELETE CASCADE, -- NULL = Standardart
	created_at      TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_maintenance_types_user ON maintenance_types(user_id);
CREATE UNIQUE INDEX idx_maintenance_types_std_key ON maintenance_types(key) WHERE user_id IS NULL;
CREATE UNIQUE INDEX idx_maintenance_types_user_label ON maintenance_types(user_id, label) WHERE user_id IS NOT NULL;

INSERT INTO maintenance_types(sort_order, key, label, grp, interval_km, interval_months) VALUES
	(1, 'oil_change', 'Motoröl + Ölfilter', 'Motoröl und Filter', 12000, 12),
	(2, 'air_filter', 'Luftfilter', 'Motoröl und Filter', 48000, 36),
	(3, 'cabin_filter', 'Innenraumfilter (Pollen)', 'Motoröl und Filter', 15000, 12),
	(4, 'fuel_filter', 'Kraftstofffilter', 'Motoröl und Filter', 60000, 48),
	(5, 'spark_plugs', 'Zündkerzen', 'Zündung', 48000, 36),
	(6, 'glow_plugs', 'Glühkerzen', 'Zündung', 120000, 72),
	(7, 'timing_belt', 'Zahnriemen', 'Riemen', 120000, 72),
	(8, 'drive_belt', 'Keil-/Rippenriemen', 'Riemen', 90000, 72),
	(9, 'brake_pads', 'Bremsbeläge', 'Bremsen', 40000, NULL),
	(10, 'brake_discs', 'Bremsscheiben', 'Bremsen', 80000, NULL),
	(11, 'brake_fluid', 'Bremsflüssigkeit', 'Bremsen', NULL, 24),
	(12, 'coolant', 'Kühlmittel', 'Flüssigkeiten', 48000, 24),
	(13, 'automatic_transmission_fluid', 'Automatikgetriebeöl', 'Flüssigkeiten', 80000, 72),
	(14, 'manual_transmission_fluid', 'Schaltgetriebeöl', 'Flüssigkeiten', 100000, 96),
	(15, 'differential_oil', 'Differenzialöl', 'Flüssigkeiten', 100000, 96),
	(16, 'power_steering_fluid', 'Servolenkungsöl', 'Flüssigkeiten', 100000, 96),
	(17, 'tire_change', 'Reifenwechsel (Sommer/Winter)', 'Reifen und Elektronik', NULL, 6),
	(18, 'tire_replacement', 'Reifenerneuerung', 'Reifen und Elektronik', 40000, 48),
	(19, 'battery', 'Batterie (Starterbatterie)', 'Reifen und Elektronik', NULL, 60),
	(20, 'wiper_blades', 'Scheibenwischerblätter', 'Reifen und Elektronik', NULL, 12),
	(21, 'inspection', 'HU/TÜV', 'Behördliche Termine', NULL, 24),
	(22, 'other', 'Sonstiges', 'Sonstiges', NULL, NULL);

ALTER TABLE cars ADD COLUMN unrecorded_default TEXT NOT NULL DEFAULT 'none'
	CHECK (unrecorded_default IN ('purchase', 'due', 'none'));

CREATE TABLE car_maintenance_settings (
	car_id          INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	type_id         INTEGER NOT NULL REFERENCES maintenance_types(id) ON DELETE CASCADE,
	tracked         INTEGER CHECK (tracked IN (0, 1)),     -- NULL = Standardauswahl
	interval_custom INTEGER NOT NULL DEFAULT 0 CHECK (interval_custom IN (0, 1)),
	interval_km     INTEGER CHECK (interval_km > 0),       -- nur bei interval_custom = 1
	interval_months INTEGER CHECK (interval_months > 0),
	active          INTEGER NOT NULL DEFAULT 1 CHECK (active IN (0, 1)),
	unrecorded      TEXT CHECK (unrecorded IN ('purchase', 'due', 'none')), -- NULL = Fahrzeug-Standard
	PRIMARY KEY (car_id, type_id)
);
CREATE INDEX idx_car_maintenance_settings_type ON car_maintenance_settings(type_id);

CREATE TABLE visits (
	id           INTEGER PRIMARY KEY,
	car_id       INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	date         TEXT NOT NULL,
	mileage_km   REAL CHECK (mileage_km >= 0),
	performed_by TEXT NOT NULL DEFAULT 'self' CHECK (performed_by IN ('self', 'shop')),
	shop         TEXT NOT NULL DEFAULT '',
	labor_cents  INTEGER CHECK (labor_cents >= 0),
	invoice      TEXT NOT NULL DEFAULT '',
	notes        TEXT NOT NULL DEFAULT '',
	created_at   TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_visits_car_date ON visits(car_id, date);

CREATE TABLE visit_items (
	id          INTEGER PRIMARY KEY,
	visit_id    INTEGER NOT NULL REFERENCES visits(id) ON DELETE CASCADE,
	type_id     INTEGER NOT NULL REFERENCES maintenance_types(id), -- NO ACTION statt RESTRICT, damit Kaskaden vom Benutzer durchlaufen
	title       TEXT NOT NULL DEFAULT '',
	cost_cents  INTEGER CHECK (cost_cents >= 0),
	tire_season TEXT CHECK (tire_season IN ('summer', 'winter', 'allseason')),
	oil_spec    TEXT NOT NULL DEFAULT '',
	oil_liters  REAL CHECK (oil_liters > 0),
	oil_norm    TEXT NOT NULL DEFAULT '',
	due_date    TEXT,
	due_km      REAL CHECK (due_km >= 0),
	notes       TEXT NOT NULL DEFAULT '',
	created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_visit_items_visit ON visit_items(visit_id);
CREATE INDEX idx_visit_items_type ON visit_items(type_id);

CREATE TABLE visit_parts (
	id          INTEGER PRIMARY KEY,
	visit_id    INTEGER NOT NULL REFERENCES visits(id) ON DELETE CASCADE,
	name        TEXT NOT NULL DEFAULT '',
	part_no     TEXT NOT NULL DEFAULT '',
	price_cents INTEGER CHECK (price_cents >= 0),
	created_at  TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_visit_parts_visit ON visit_parts(visit_id);
