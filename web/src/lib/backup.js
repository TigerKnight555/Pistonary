import { num } from './format.js';

const STALE_MS = 3 * 24 * 60 * 60 * 1000;

export function fileSize(bytes) {
  if (bytes < 1024 * 1024) return `${num(Math.max(1, Math.round(bytes / 1024)))} KB`;
  if (bytes < 1024 ** 3) return `${num(bytes / 1024 ** 2, 1)} MB`;
  return `${num(bytes / 1024 ** 3, 2)} GB`;
}

export const dateTime = iso =>
  iso ? new Date(iso).toLocaleString('de-DE', { dateStyle: 'medium', timeStyle: 'short' }) : '–';

// Hinweis für Admins auf dem Dashboard; '' = alles in Ordnung.
export function backupWarning(status, now = Date.now()) {
  if (!status?.enabled) return '';
  if (status.lastError) return 'Die letzte Sicherung ist fehlgeschlagen.';
  if (!status.lastSuccess) return 'Es gibt noch keine Sicherung.';
  if (now - Date.parse(status.lastSuccess) > STALE_MS) return 'Die letzte Sicherung ist älter als 3 Tage.';
  return '';
}
