// Fahrzeugseite: Tabs, Reifen, Ausstattung und Wert (ohne DOM).
import { parseDecimal, toCents, kmToOdo, odoToKm } from './format.js';

// Teil B ergänzt hier 'teile'.
export const CAR_TABS = [
  ['details', 'Details'],
  ['reifen', 'Reifen'],
  ['ausstattung', 'Ausstattung'],
  ['wert', 'Wert'],
  ['fin', 'Fahrzeugdaten (FIN)'],
];

// Ein neues Fahrzeug hat nur Details; Unbekanntes führt dorthin.
export const carTab = (id, tab) => (id !== 'new' && CAR_TABS.some(([k]) => k === tab) ? tab : 'details');
export const carTabPath = (id, tab) => (tab === 'details' ? `/cars/${id}` : `/cars/${id}/${tab}`);

export const TIRE_SEASONS = { summer: 'Sommer', winter: 'Winter', allseason: 'Ganzjahres' };

export function tireForm(set, unit, today) {
  return {
    name: set?.name ?? '', season: set?.season ?? 'summer', size: set?.size ?? '', brand: set?.brand ?? '',
    dot: set?.dot ?? '', treadMm: set?.treadMm ?? '', treadDate: set ? (set.treadDate ?? '') : today,
    storage: set?.storage ?? '', kmBefore: kmToOdo(set?.kmBefore ?? null, unit) ?? '', notes: set?.notes ?? '',
    oldKmBefore: set?.kmBefore ?? null,
  };
}

export function toTireInput(f, unit) {
  const tread = parseDecimal(f.treadMm);
  return {
    name: f.name.trim(), season: f.season, size: f.size.trim(), brand: f.brand.trim(), dot: f.dot.trim(),
    treadMm: tread,
    // Ohne Profilwert gibt es nichts, das gemessen wurde.
    treadDate: tread == null ? null : f.treadDate || null,
    storage: f.storage.trim(), kmBefore: odoToKm(parseDecimal(f.kmBefore), unit, f.oldKmBefore), notes: f.notes,
  };
}

export const EQUIPMENT = [
  'Klimaanlage', 'Schiebedach', 'Ledersitze', 'Sportsitze', 'Tempomat', 'ABS', 'Servolenkung', 'Zentralverriegelung',
  'Elektrische Fensterheber', 'Elektrische Spiegel', 'Alufelgen', 'Nebelscheinwerfer', 'Heckspoiler', 'Sperrdifferenzial',
  'Radio / Kassette', 'CD-Wechsler', 'Premium-Soundsystem', 'Anhängerkupplung',
];
export const EQUIPMENT_STATES = { original: 'original', retrofit: 'nachgerüstet', removed: 'ausgebaut' };

export function openSuggestions(items) {
  const have = new Set(items.map(e => e.name.toLowerCase()));
  return EQUIPMENT.filter(n => !have.has(n.toLowerCase()));
}

export function valuationInput(f) {
  return { date: f.date, valueCents: toCents(f.value), source: f.source.trim() };
}

// valuations: neueste zuerst. Ohne Angabe bleibt das Ergebnis leer (keine Schätzung).
export function valueSummary(purchaseCents, costCents, valuations) {
  const latest = valuations[0] ?? null;
  const both = latest != null && purchaseCents != null;
  return {
    latest,
    changeCents: both ? latest.valueCents - purchaseCents : null,
    netCents: both && costCents != null ? purchaseCents + costCents - latest.valueCents : null,
  };
}

// Punkte des Wertverlaufs, x nach Datum; null unter zwei Werten.
export function chartPoints(valuations, width, height, pad = 12) {
  if (valuations.length < 2) return null;
  const rows = [...valuations].sort((a, b) => a.date.localeCompare(b.date) || a.id - b.id);
  const times = rows.map(v => Date.parse(v.date));
  const values = rows.map(v => v.valueCents);
  const scale = (v, min, max) => (max === min ? 0.5 : (v - min) / (max - min));
  const [t0, t1] = [times[0], times.at(-1)];
  const [lo, hi] = [Math.min(...values), Math.max(...values)];
  return {
    lo, hi, from: rows[0].date, to: rows.at(-1).date,
    points: rows.map((v, i) => ({
      ...v,
      x: Math.round(pad + scale(times[i], t0, t1) * (width - 2 * pad)),
      y: Math.round(height - pad - scale(v.valueCents, lo, hi) * (height - 2 * pad)),
    })),
  };
}
