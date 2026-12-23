// Reine Logik des Dashboards.
import { MI, kmToOdo, fdate, num, eur } from './format.js';

export const PERIODS = { 0: 'Gesamt', 1: 'Letzter Monat', 3: 'Letztes Quartal', 6: 'Letztes Halbjahr', 12: 'Letztes Jahr' };

const RANK = { none: 0, ok: 1, soon: 2, overdue: 3 };

// Die dringendsten Arten aus overview.types: Überfällige immer zuerst, dann nach
// Prognose- bzw. Fälligkeitsdatum ("sofort fällig" vorn, ohne Datum zuletzt),
// bei Gleichstand nach Status.
export function upcoming(entries, limit = 6) {
  const key = e => (e.assumed === 'due' ? '' : (e.forecastDate ?? e.dueDate ?? '9999-99-99'));
  const late = e => (e.status === 'overdue' ? 0 : 1);
  return entries
    .filter(e => e.tracked && e.interval.active && e.status !== 'none'
      && (e.dueDate || e.dueKm != null || e.assumed === 'due'))
    .sort((a, b) => late(a) - late(b) || key(a).localeCompare(key(b)) || RANK[b.status] - RANK[a.status])
    .slice(0, limit);
}

const TITLES = {
  overdue: 'Wartung überfällig', soon: 'Wartung bald fällig', ok: 'Alle Wartungen OK', none: 'Wartungen nicht erfasst',
};

// Zählung der überwachten Arten.
export function statusSummary(entries) {
  const tracked = entries.filter(e => e.tracked);
  const counts = { overdue: 0, soon: 0, ok: 0, none: 0 };
  for (const e of tracked) counts[e.status]++;
  const worst = tracked.reduce((w, e) => (RANK[e.status] > RANK[w] ? e.status : w), 'none');
  return { tracked, counts, worst, title: tracked.length ? TITLES[worst] : 'Keine Wartungsarten ausgewählt' };
}

export const addDays = (iso, n) => new Date(Date.parse(iso) + n * 864e5).toISOString().slice(0, 10);

export function todoChip(until, today, soonDays = 30) {
  if (!until) return { status: 'none', text: 'offen' };
  const status = until <= today ? 'overdue' : until <= addDays(today, soonDays) ? 'soon' : 'none';
  return { status, text: `bis ${fdate(until)}` };
}

export const todoToForm = t => ({
  title: t?.title ?? '', typeId: t?.typeId ?? '', until: t?.until ?? '', notes: t?.notes ?? '',
});

export const toTodoInput = f => ({
  title: f.title.trim(), typeId: f.typeId ? Number(f.typeId) : null, until: f.until || null, notes: f.notes.trim(),
});

// Nächstes (d = 1) oder vorheriges (d = -1) Fahrzeug, am Ende von vorn.
export function stepCar(cars, id, d) {
  const i = cars.findIndex(c => c.id === id);
  return cars[(i + d + cars.length) % cars.length]?.id ?? null;
}

// Wischrichtung: nach links = nächstes (1), nach rechts = vorheriges (-1), sonst 0.
export function swipeStep(dx, dy) {
  if (Math.abs(dx) <= 40 || Math.abs(dx) <= Math.abs(dy)) return 0;
  return dx < 0 ? 1 : -1;
}

// Kilometerzähler: mindestens sechs Stellen in der Tacho-Einheit.
export function odometer(km, unit) {
  const v = Math.round(kmToOdo(km ?? 0, unit));
  return { digits: [...String(v).padStart(6, '0')], label: `${num(v)} ${unit === 'mi' ? 'mi' : 'km'}` };
}

// Variable Kosten je Strecke; "" = unbekannt.
export function perDistanceText(per100KmCents, unit) {
  if (per100KmCents == null) return '';
  return unit === 'mi' ? `${eur(per100KmCents * MI)} je 100 mi` : `${eur(per100KmCents)} je 100 km`;
}

// Anteile der Kosten-Antwort für Balken und Legende.
export function costParts(c) {
  return [
    ['Kraftstoff', c.fuelCents, 'var(--brand)'],
    ['Wartung', c.maintenanceCents, 'var(--brand-2)'],
    ['Ereignisse', c.eventsCents, 'var(--brand-3)'],
    ['Sonstige Kosten', c.expensesCents, 'var(--warn)'],
    ['Fixkosten (Steuer, Versicherung)', c.fixedCents, 'var(--muted)'],
  ]
    .filter(([, cents]) => cents > 0)
    .map(([label, cents, color]) => ({
      label, cents, color,
      share: c.totalCents > 0 ? (cents / c.totalCents) * 100 : 0,
      perMonthCents: Math.round(cents / c.months),
    }));
}
