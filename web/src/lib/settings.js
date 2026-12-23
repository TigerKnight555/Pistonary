// Reine Helfer der Einstellungen und Benutzerverwaltung.
import { kmToOdo } from './format.js';

// Vorwarnstrecke im Eingabefeld: ganze Zahlen in der gewählten Einheit.
export const soonKmInput = (km, unit) => Math.round(kmToOdo(km, unit));

// SQLite-Zeitstempel (UTC, "JJJJ-MM-TT hh:mm:ss") als deutsches Datum.
export function createdDate(utc) {
  const d = new Date(`${utc.replace(' ', 'T')}Z`);
  return Number.isNaN(d.getTime()) ? '–' : d.toLocaleDateString('de-DE');
}

export const carCount = n => `${n} ${n === 1 ? 'Fahrzeug' : 'Fahrzeuge'}`;
