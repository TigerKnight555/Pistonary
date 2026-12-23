-- Phase 8 "Teilen": Mitbenutzer eines Fahrzeugs. Der Besitzer bleibt cars.owner_id.
CREATE TABLE car_shares (
	car_id     INTEGER NOT NULL REFERENCES cars(id) ON DELETE CASCADE,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	created_at TEXT NOT NULL DEFAULT (datetime('now')),
	PRIMARY KEY (car_id, user_id)
);
CREATE INDEX idx_car_shares_user ON car_shares(user_id);
