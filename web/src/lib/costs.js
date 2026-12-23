// Reine Logik der Kostenseite: Ereignisse, sonstige Kosten, Jahresübersicht.
import { parseDecimal, toCents, kmToOdo, odoToKm, fdate } from './format.js';

export const EVENT_TYPES = {
  repair: 'Reparatur', modification: 'Umbau / Modifikation', inspection: 'Inspektion', tire_change: 'Reifenwechsel',
  maintenance: 'Wartung', brake_service: 'Bremsenservice', engine_oil: 'Motoröl', oil_filter: 'Ölfilter',
  spark_plugs: 'Zündkerzen', filter_change: 'Filterwechsel', accident: 'Unfall / Schaden', other: 'Sonstiges',
};

const centsToForm = c => (c == null ? '' : c / 100);

export const eventForm = (e, unit, today) => ({
  title: e?.title ?? '',
  type: e?.type ?? 'repair',
  date: e?.date ?? today,
  mileage: kmToOdo(e?.mileageKm ?? null, unit) ?? '',
  cost: centsToForm(e?.costCents),
  description: e?.description ?? '',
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

export const expenseForm = (e, today) => ({
  date: e?.date ?? today,
  description: e?.description ?? '',
  category: e?.category ?? '',
  amount: centsToForm(e?.amountCents),
  notes: e?.notes ?? '',
});

export const toExpenseInput = f => ({
  date: f.date,
  description: f.description.trim(),
  category: f.category.trim(),
  amountCents: toCents(f.amount),
  notes: f.notes.trim(),
});

export function validateEvent(input) {
  if (!input.title) return 'Bitte einen Titel angeben.';
  if (!input.date) return 'Bitte ein Datum angeben.';
  return '';
}

export function validateExpense(input) {
  if (!input.date) return 'Bitte ein Datum angeben.';
  if (!input.description) return 'Bitte eine Beschreibung angeben.';
  if (input.amountCents == null) return 'Bitte einen Betrag angeben.';
  return '';
}

export const categories = expenses =>
  [...new Set(expenses.map(e => e.category).filter(Boolean))].sort((a, b) => a.localeCompare(b, 'de'));

const matches = (query, texts) => {
  const q = query.trim().toLowerCase();
  return !q || texts.join(' ').toLowerCase().includes(q);
};

export const filterEvents = (events, query, type) =>
  events.filter(e => (!type || e.type === type)
    && matches(query, [fdate(e.date), e.title, EVENT_TYPES[e.type] ?? e.type, e.description, e.notes]));

// category: null = alle, '' = ohne Kategorie.
export const filterExpenses = (expenses, query, category) =>
  expenses.filter(e => (category == null || e.category === category)
    && matches(query, [fdate(e.date), e.description, e.category, e.notes]));

// Sortiert nach Datum oder Betrag (dir 1 = aufsteigend); bei Gleichstand neueste zuerst.
export function sortEntries(list, key, dir) {
  const of = key === 'amount' ? e => e.amountCents ?? e.costCents ?? 0 : e => e.date;
  return [...list].sort((a, b) => {
    const x = of(a);
    const y = of(b);
    return (x < y ? -1 : x > y ? 1 : 0) * dir || b.date.localeCompare(a.date) || b.id - a.id;
  });
}

export const sumCents = list => list.reduce((sum, e) => sum + (e.amountCents ?? e.costCents ?? 0), 0);

// Nur ein Jahr ohne jede Zahl: nichts zu zeigen.
export const hasYearData = years => years.some(y => y.totalCents > 0 || y.liters > 0 || y.distanceKm != null);

// Auswahl 'all' oder 'v:<Wert>'; gibt es den Wert nicht mehr, gilt wieder "Alle".
export const validFilter = (filter, options) => (options.some(([v]) => filter === `v:${v}`) ? filter : 'all');
