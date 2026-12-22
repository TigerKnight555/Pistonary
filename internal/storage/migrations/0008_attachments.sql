-- Anhänge: Die Datei liegt unter <Datenverzeichnis>/uploads, hier nur Metadaten.
-- AUTOINCREMENT: Eine ID darf nie wiederverwendet werden, weil der Browser
-- Bilder unter ?v=<id> dauerhaft zwischenspeichert.
CREATE TABLE attachments (
	id           INTEGER PRIMARY KEY AUTOINCREMENT,
	car_id       INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	visit_id     INTEGER REFERENCES visits(id) ON DELETE SET NULL,
	kind         TEXT NOT NULL CHECK (kind IN ('car_image', 'plate', 'invoice', 'photo')),
	file_name    TEXT NOT NULL UNIQUE,
	content_type TEXT NOT NULL,
	size_bytes   INTEGER NOT NULL CHECK (size_bytes >= 0),
	created_at   TEXT NOT NULL DEFAULT (datetime('now'))
);
CREATE INDEX idx_attachments_car ON attachments(car_id);
CREATE INDEX idx_attachments_visit ON attachments(visit_id);
CREATE UNIQUE INDEX idx_attachments_car_image ON attachments(car_id) WHERE kind = 'car_image';
