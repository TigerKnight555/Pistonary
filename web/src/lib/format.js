// Formatierung und Einheiten. Gespeichert wird immer in km, Cent und PS.
export const MI = 1.609344;

const nfCache = {};
const nf = d => (nfCache[d] ??= new Intl.NumberFormat('de-DE', { minimumFractionDigits: d, maximumFractionDigits: d }));
export const num = (n, d = 0) => (n == null || Number.isNaN(n) ? '–' : nf(d).format(n));

const eurF = new Intl.NumberFormat('de-DE', { style: 'currency', currency: 'EUR' });
export const eur = cents => eurF.format((cents ?? 0) / 100);

export function parseDecimal(v) {
  if (v == null || v === '') return null;
  const n = parseFloat(String(v).replace(',', '.'));
  return Number.isNaN(n) ? null : n;
}

export const toCents = v => {
  const n = parseDecimal(v);
  return n == null ? null : Math.round(n * 100);
};

export const ps2kw = p => Math.round(p * 0.73549875);
export const kw2ps = k => Math.round(k * 1.35962);

const round2 = x => Math.round(x * 100) / 100;

// km -> Anzeige in der Tacho-Einheit des Fahrzeugs (2 Nachkommastellen)
export const kmToOdo = (km, unit) => (km == null ? null : round2(unit === 'mi' ? km / MI : km));

// Anzeige -> km. Ist der Wert unverändert, bleibt der alte km-Wert erhalten
// (sonst würde jede Speicherung eines Meilen-Tachos den Wert verschieben).
export function odoToKm(v, unit, oldKm = null) {
  if (v == null) return null;
  if (oldKm != null && kmToOdo(oldKm, unit) === v) return oldKm;
  return unit === 'mi' ? v * MI : v;
}

// Wechsel der Eingabe-Einheit: ein unveränderter Wert (oldKm) wird umgerechnet,
// selbst Getipptes bleibt stehen und gilt ab jetzt in der neuen Einheit.
export function switchOdo(value, from, to, oldKm = null) {
  const v = parseDecimal(value);
  return v != null && oldKm != null && kmToOdo(oldKm, from) === v ? kmToOdo(oldKm, to) : value;
}

// Umgerechneter Wert unter dem Eingabefeld, sobald Meilen im Spiel sind.
export function odoHint(value, odo, unit, oldKm = null) {
  const v = parseDecimal(value);
  if (v == null || (odo !== 'mi' && unit !== 'mi')) return '';
  const km = odoToKm(v, odo, oldKm);
  return odo === 'mi' ? `= ${num(km, 1)} km` : `= ${num(kmToOdo(km, 'mi'), 1)} mi`;
}

// Fahrleistung der Meilen-Ansicht aus dem km-Wert der API (period: 'month' | 'year').
export const mileageLabelMi = (km, period) =>
  km == null ? '' : `Ø ${num(km / MI, 0)} mi/${period === 'month' ? 'Monat' : 'Jahr'}`;

export function powerText(car) {
  if (car.powerPs == null) return '–';
  return car.powerUnit === 'kW' ? `${num(ps2kw(car.powerPs))} kW` : `${num(car.powerPs)} PS`;
}

const FUEL_COLORS = { Benzin: 'var(--brand-2)', Diesel: 'var(--muted)', Elektro: 'var(--brand-3)', Hybrid: 'var(--brand)' };
export const fuelColor = f => FUEL_COLORS[f] ?? 'var(--text)';

// ISO-Datum (JJJJ-MM-TT) -> TT.MM.JJJJ
// Zeile aus vorausgefüllten Angaben, Leeres entfällt: „Heute · Super E10“.
export const summary = (date, today, ...rest) =>
  [date === today ? 'Heute' : date ? fdate(date) : 'Ohne Datum', ...rest].map(x => String(x ?? '').trim()).filter(Boolean).join(' · ');

export const fdate = iso => (iso && iso.length >= 10 ? `${iso.slice(8, 10)}.${iso.slice(5, 7)}.${iso.slice(0, 4)}` : '–');
