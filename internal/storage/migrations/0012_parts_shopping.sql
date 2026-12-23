-- Phase 7 "Garage-Extras", Teil B: Teilekatalog, Einkaufsliste, Katalog-Link.
CREATE TABLE catalog_parts (
	id         INTEGER PRIMARY KEY,
	car_id     INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	name       TEXT NOT NULL,
	type_id    INTEGER REFERENCES maintenance_types(id) ON DELETE SET NULL,
	oem_no     TEXT NOT NULL DEFAULT '',
	notes      TEXT NOT NULL DEFAULT '',
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_catalog_parts_car ON catalog_parts(car_id);
CREATE INDEX idx_catalog_parts_type ON catalog_parts(type_id);

CREATE TABLE catalog_part_numbers (
	id         INTEGER PRIMARY KEY,
	part_id    INTEGER NOT NULL REFERENCES catalog_parts(id) ON DELETE CASCADE,
	brand      TEXT NOT NULL DEFAULT '',
	number     TEXT NOT NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_catalog_part_numbers_part ON catalog_part_numbers(part_id);

CREATE TABLE shopping_items (
	id         INTEGER PRIMARY KEY,
	car_id     INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	name       TEXT NOT NULL,
	part_no    TEXT NOT NULL DEFAULT '',
	done       INTEGER NOT NULL DEFAULT 0 CHECK (done IN (0, 1)),
	type_id    INTEGER REFERENCES maintenance_types(id) ON DELETE SET NULL,
	created_at TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_shopping_items_car ON shopping_items(car_id);
CREATE INDEX idx_shopping_items_type ON shopping_items(type_id);

ALTER TABLE cars ADD COLUMN catalog_url TEXT NOT NULL DEFAULT '';
