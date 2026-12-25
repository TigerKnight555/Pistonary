// Reine Logik der Kostenseite. "Andere Kosten" sind zwei Tabellen mit einer Oberfläche:
// Ausgaben (kind 'expense': Zubehör, Parken …) und Ereignisse (kind 'event': Umbau, Unfall …).
import { parseDecimal, toCents, kmToOdo, odoToKm, fdate } from './format.js';

export const EVENT_TYPES = {
  repair: 'Reparatur', modification: 'Umbau / Modifikation', inspection: 'Inspektion', tire_change: 'Reifenwechsel',
  maintenance: 'Wartung', brake_service: 'Bremsenservice', engine_oil: 'Motoröl', oil_filter: 'Ölfilter',
  spark_plugs: 'Zündkerzen', filter_change: 'Filterwechsel', accident: 'Unfall / Schaden', other: 'Sonstiges',
};

// Reparaturen und regelmäßige Arbeiten gehören zur Wartung; ihre Typen gibt es nur noch
// für vorhandene Einträge.
export const kindOptions = item => [
  ...(item?.kind === 'event' ? [] : [['expense', 'Ausgabe (Zubehör, Parken, Maut …)']]),
  ...(item?.kind === 'expense' ? [] : Object.entries(EVENT_TYPES)
    .filter(([k]) => ['modification', 'accident', 'other'].includes(k) || k === item?.type)),
];

// Beide Tabellen als eine Liste.
export const mergeEntries = (events, expenses) => [
  ...events.map(e => ({
    kind: 'event', id: e.id, date: e.date, title: e.title, group: EVENT_TYPES[e.type] ?? e.type, cents: e.costCents,
    mileageKm: e.mileageKm, description: e.description, notes: e.notes, item: { ...e, kind: 'event' },
  })),
  ...expenses.map(e => ({
    kind: 'expense', id: e.id, date: e.date, title: e.description, group: e.category || 'Ausgabe', cents: e.amountCents,
    mileageKm: null, description: '', notes: e.notes, item: { ...e, kind: 'expense' },
  })),
];

export const groups = list => [...new Set(list.map(e => e.group))].sort((a, b) => a.localeCompare(b, 'de'));

const centsToForm = c => (c == null ? '' : c / 100);

// Ein Formular für beide; type 'expense' = Ausgabe, sonst Ereignistyp.
export const costForm = (e, unit, today) => ({
  type: !e || e.kind === 'expense' ? 'expense' : e.type,
  title: (e?.kind === 'expense' ? e.description : e?.title) ?? '',
  date: e?.date ?? today,
  cost: centsToForm(e?.kind === 'expense' ? e.amountCents : e?.costCents),
  category: e?.category ?? '',
  mileage: kmToOdo(e?.mileageKm ?? null, unit) ?? '',
  description: (e?.kind === 'event' && e.description) || '',
  notes: e?.notes ?? '',
});

// oldKm = bisheriger Wert: bleibt bei unveränderter Anzeige erhalten (Meilen-Tacho).
// f.odo: im Dialog gewählte Einheit, sonst die des Fahrzeugs.
export function toEventInput(f, unit, oldKm = null) {
  return {
    title: f.title.trim(),
    type: f.type,
    date: f.date,
    mileageKm: odoToKm(parseDecimal(f.mileage), f.odo ?? unit, oldKm),
    costCents: toCents(f.cost),
    description: f.description.trim(),
    notes: f.notes.trim(),
  };
}

export const toExpenseInput = f => ({
  date: f.date,
  description: f.title.trim(),
  category: f.category.trim(),
  amountCents: toCents(f.cost),
  notes: f.notes.trim(),
});

export function validateEvent(input) {
  if (!input.title) return 'Bitte einen Titel angeben.';
  if (!input.date) return 'Bitte ein Datum angeben.';
  return '';
}

export function validateExpense(input) {
  if (!input.date) return 'Bitte ein Datum angeben.';
  if (!input.description) return 'Bitte einen Titel angeben.';
  if (input.amountCents == null) return 'Bitte einen Betrag angeben.';
  return '';
}

export const categories = expenses =>
  [...new Set(expenses.map(e => e.category).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'de'));

const matches = (query, texts) => {
  const q = query.trim().toLowerCase();
  return !q || texts.join(' ').toLowerCase().includes(q);
};

// group: null = alle.
export const filterEntries = (list, query, group) =>
  list.filter(e => (group == null || e.group === group)
    && matches(query, [fdate(e.date), e.title, e.group, e.description, e.notes]));

// Sortiert nach Datum oder Betrag (dir 1 = aufsteigend); bei Gleichstand neueste zuerst.
export function sortEntries(list, key, dir) {
  const of = key === 'amount' ? e => e.cents ?? 0 : e => e.date;
  return [...list].sort((a, b) => {
    const x = of(a);
    const y = of(b);
    return (x < y ? -1 : x > y ? 1 : 0) * dir || b.date.localeCompare(a.date) || b.id - a.id;
  });
}

export const sumCents = list => list.reduce((sum, e) => sum + (e.cents ?? 0), 0);

// Nur ein Jahr ohne jede Zahl: nichts zu zeigen.
export const hasYearData = years => years.some(y => y.totalCents > 0 || y.liters > 0 || y.distanceKm != null);

// Auswahl 'all' oder 'v:<Wert>'; gibt es den Wert nicht mehr, gilt wieder "Alle".
export const validFilter = (filter, options) => (options.some(([v]) => filter === `v:${v}`) ? filter : 'all');
