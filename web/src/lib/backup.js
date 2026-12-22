import { num } from './format.js';

const STALE_MS = 3 * 24 * 60 * 60 * 1000;

export function fileSize(bytes) {
  if (bytes < 1024 * 1024) return `${num(Math.max(1, Math.round(bytes / 1024)))} KB`;
  if (bytes < 1024 ** 3) return `${num(bytes / 1024 ** 2, 1)} MB`;
  return `${num(bytes / 1024 ** 3, 2)} GB`;
}

export const dateTime = iso =>
  iso ? new Date(iso).toLocaleString('de-DE', { dateStyle: 'medium', timeStyle: 'short' }) : '–';

const SKEW_MS = 5 * 60 * 1000;

// Hinweis für Admins auf dem Dashboard; '' = alles in Ordnung. Ein Zeitpunkt in
// der Zukunft stammt von einer falsch gehenden Uhr und zählt nicht.
export function backupWarning(status, now = Date.now()) {
  if (!status?.enabled) return '';
  if (status.lastError) return 'Die letzte Sicherung ist fehlgeschlagen.';
  const last = Date.parse(status.lastSuccess);
  if (!(last - now < SKEW_MS)) return 'Es gibt noch keine Sicherung.';
  if (now - last > STALE_MS) return 'Die letzte Sicherung ist älter als 3 Tage.';
  if (status.secondError) return 'Die Kopie der Sicherung ins zweite Ziel ist fehlgeschlagen.';
  if (status.lastWarning) return 'Zur letzten Sicherung gibt es eine Warnung.';
  return '';
}

// Nur eine Ablehnung (4xx) heißt sicher: Die Wiederherstellung hat nicht begonnen.
// Bricht die Verbindung ab oder meldet ein Proxy 5xx, läuft sie womöglich schon.
export async function confirmRestore(send) {
  try {
    await send();
    return true;
  } catch (e) {
    if (e.status >= 400 && e.status < 500) throw e;
    return false;
  }
}
