CREATE TABLE cars (
	id                   INTEGER PRIMARY KEY,
	owner_id             INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	manufacturer         TEXT NOT NULL,
	model                TEXT NOT NULL,
	year                 INTEGER,
	power_ps             INTEGER,
	power_unit           TEXT NOT NULL DEFAULT 'PS' CHECK (power_unit IN ('PS', 'kW')),
	fuel                 TEXT NOT NULL DEFAULT '',
	transmission         TEXT NOT NULL DEFAULT '',
	engine_ccm           INTEGER,
	mileage_km           REAL,
	odo_unit             TEXT NOT NULL DEFAULT 'km' CHECK (odo_unit IN ('km', 'mi')),
	plate                TEXT NOT NULL DEFAULT '',
	notes                TEXT NOT NULL DEFAULT '',
	tax_cents            INTEGER,
	insurance_cents      INTEGER,
	purchase_date        TEXT,
	purchase_price_cents INTEGER,
	created_at           TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_cars_owner ON cars(owner_id);
