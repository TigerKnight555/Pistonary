-- Merkt sich, welche Datensätze einer Importquelle (z. B. 'v1') schon übernommen
-- wurden, damit der Import wiederholt laufen kann, ohne Doppelungen zu erzeugen.
CREATE TABLE import_map (
	source TEXT NOT NULL,
	kind   TEXT NOT NULL,
	old_id INTEGER NOT NULL,
	new_id INTEGER NOT NULL,
	PRIMARY KEY (source, kind, old_id)
);
