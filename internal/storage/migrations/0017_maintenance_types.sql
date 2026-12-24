-- Bremsen nach Achse und Bauart, sinnvollere Gruppen, zwei neue Arten.
-- Platz zum Einsortieren schaffen.
UPDATE maintenance_types SET sort_order = sort_order * 10 WHERE user_id IS NULL;

UPDATE maintenance_types SET grp = 'Reifen' WHERE user_id IS NULL AND key IN ('tire_change', 'tire_replacement');
UPDATE maintenance_types SET grp = 'Batterie und Wischer' WHERE user_id IS NULL AND key IN ('battery', 'wiper_blades');
UPDATE maintenance_types SET grp = 'Inspektion und HU' WHERE user_id IS NULL AND key = 'inspection';
UPDATE maintenance_types SET grp = 'Flüssigkeiten und Klima' WHERE user_id IS NULL AND grp = 'Flüssigkeiten';
UPDATE maintenance_types SET interval_months = 72 WHERE user_id IS NULL AND key = 'tire_replacement';

-- Die alten Sammelarten bleiben für vorhandene Einträge. Welche Achse gemeint
-- war, weiß nur der Benutzer; er kann sie im Termin zuordnen.
UPDATE maintenance_types SET label = 'Bremsbeläge (ohne Achse)', sort_order = 116 WHERE user_id IS NULL AND key = 'brake_pads';
UPDATE maintenance_types SET label = 'Bremsscheiben (ohne Achse)', sort_order = 117 WHERE user_id IS NULL AND key = 'brake_discs';

INSERT INTO maintenance_types(sort_order, key, label, grp, interval_km, interval_months) VALUES
	(91, 'brake_pads_front', 'Bremsbeläge vorn', 'Bremsen', 40000, NULL),
	(92, 'brake_discs_front', 'Bremsscheiben vorn', 'Bremsen', 80000, NULL),
	(93, 'drum_brakes_front', 'Trommelbremsen vorn', 'Bremsen', 100000, NULL),
	(94, 'brake_pads_rear', 'Bremsbeläge hinten', 'Bremsen', 40000, NULL),
	(95, 'brake_discs_rear', 'Bremsscheiben hinten', 'Bremsen', 80000, NULL),
	(96, 'drum_brakes_rear', 'Trommelbremsen hinten', 'Bremsen', 100000, NULL),
	(165, 'ac_service', 'Klimaanlage (Service)', 'Flüssigkeiten und Klima', NULL, 24),
	(205, 'service', 'Inspektion (nach Hersteller)', 'Inspektion und HU', 15000, 12);

-- Einstellungen der Sammelarten gelten für beide Achsen weiter. Die Auswahl wird
-- nur übernommen, wo es keine Einträge gibt; sonst zeigt erst die Zuordnung, was
-- das Fahrzeug hat.
INSERT INTO car_maintenance_settings(car_id, type_id, tracked, interval_custom, interval_km, interval_months, active, unrecorded)
	SELECT s.car_id, n.id,
		CASE WHEN EXISTS(SELECT 1 FROM visit_items i JOIN visits v ON v.id = i.visit_id
			WHERE v.car_id = s.car_id AND i.type_id = s.type_id) THEN NULL ELSE s.tracked END,
		s.interval_custom, s.interval_km, s.interval_months, s.active, s.unrecorded
	FROM car_maintenance_settings s
	JOIN maintenance_types o ON o.id = s.type_id AND o.user_id IS NULL
	JOIN maintenance_types n ON n.user_id IS NULL AND n.key IN (o.key || '_front', o.key || '_rear')
	WHERE o.key IN ('brake_pads', 'brake_discs');

-- Arten mit Einträgen lassen sich ab jetzt abwählen. Was bisher trotz "abgewählt"
-- sichtbar war, bleibt es; die Sammelarten erscheinen nur noch mit Einträgen.
UPDATE car_maintenance_settings SET tracked = NULL
	WHERE type_id IN (SELECT id FROM maintenance_types WHERE user_id IS NULL AND key IN ('brake_pads', 'brake_discs'))
	OR tracked = 0 AND type_id NOT IN (SELECT id FROM maintenance_types WHERE user_id IS NULL AND key = 'other')
		AND EXISTS(SELECT 1 FROM visit_items i JOIN visits v ON v.id = i.visit_id
			WHERE v.car_id = car_maintenance_settings.car_id AND i.type_id = car_maintenance_settings.type_id);
