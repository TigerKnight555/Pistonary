// Formularlogik für Tankungen: Umrechnung zwischen Anzeige-Strings und API-Daten.
import { parseDecimal, toCents, kmToOdo, odoToKm, num, fdate, MI } from './format.js';

export function emptyRefuelForm(today, last = null) {
  return {
    date: today, mileage: '', liters: '', ppl: '', total: '', partial: false, missed: false,
    grade: last?.grade ?? '', station: last?.station ?? '', notes: '',
  };
}

export function refuelToForm(r, odoUnit) {
  return {
    date: r.date,
    mileage: kmToOdo(r.mileageKm, odoUnit) ?? '',
    liters: r.liters,
    ppl: r.liters > 0 ? (r.priceCents / 100 / r.liters).toFixed(3) : '',
    total: (r.priceCents / 100).toFixed(2),
    partial: r.partial,
    missed: r.missed,
    grade: r.grade,
    station: r.station,
    notes: r.notes,
  };
}

// Zwei der drei Werte (Liter 'l', Preis/Liter 'ppl', Gesamt 'p') reichen: der zuletzt bearbeitete bleibt,
// der am längsten nicht bearbeitete wird berechnet. order = Bearbeitungsreihenfolge (zuletzt = hinten).
export function recalc(f, order, edited) {
  order = order.filter(x => x !== edited).concat(edited);
  const field = { l: 'liters', p: 'total', ppl: 'ppl' };
  const val = k => parseDecimal(f[field[k]]);
  const [t, a, b] = order;
  if (val(a) != null && val(b) != null) {
    const L = val('l');
    const P = val('p');
    const Pp = val('ppl');
    if (t === 'p') f.total = (L * Pp).toFixed(2);
    else if (t === 'ppl' && L) f.ppl = (P / L).toFixed(3);
    else if (t === 'l' && Pp) f.liters = (P / Pp).toFixed(2);
  }
  return order;
}

// f.odo: im Dialog gewählte Einheit, sonst die des Fahrzeugs.
export function toRefuelInput(f, odoUnit, oldKm = null) {
  const mileage = parseDecimal(f.mileage);
  return {
    date: f.date,
    liters: parseDecimal(f.liters),
    priceCents: toCents(f.total),
    mileageKm: mileage == null ? null : odoToKm(mileage, f.odo ?? odoUnit, oldKm),
    partial: !!f.partial,
    missed: !!f.missed,
    grade: f.grade.trim(),
    station: f.station.trim(),
    notes: f.notes.trim(),
  };
}

export function validateRefuel(input) {
  if (!input.date) return 'Bitte ein Datum angeben.';
  if (input.mileageKm == null) return 'Bitte den Tachostand angeben.';
  if (input.liters == null || input.liters <= 0 || input.priceCents == null) {
    return 'Bitte zwei der Werte Liter, Preis pro Liter und Gesamtpreis angeben.';
  }
  return '';
}

// Nicht blockierender Hinweis zu Datum und km-Stand (wie refCalc im Prototyp); '' = alles plausibel.
// editId = die gerade bearbeitete Tankung, sie zählt nicht mit.
export function refuelHint({ date, mileageKm }, refuelings, editId = null, odoUnit = 'km') {
  if (!date || mileageKm == null) return '';
  const others = refuelings
    .filter(r => r.id !== editId)
    .sort((a, b) => a.date.localeCompare(b.date) || a.mileageKm - b.mileageKm);
  const same = r => Math.abs(r.mileageKm - mileageKm) < 0.5;
  if (others.some(r => r.date === date && same(r))) return 'Achtung: Eine Tankung mit diesem Datum und Kilometerstand gibt es schon.';
  const prev = others.filter(r => r.date <= date && !same(r)).pop();
  const next = others.find(r => r.date > date);
  return neighbourHint(mileageKm, prev, next, odoUnit);
}

const distText = (km, odoUnit) => `${num(odoUnit === 'mi' ? km / MI : km, 0)} ${odoUnit === 'mi' ? 'mi' : 'km'}`;

// Art eines km-Stands, wie sie nach "als" bzw. "als … späteren" steht.
const KINDS = {
  refueling: ['bei der', 'Tankung'],
  visit: ['beim', 'Werkstatttermin'],
  event: ['beim', 'Ereignis'],
};

// Vergleich mit dem Stand davor (prev) und danach (next).
function neighbourHint(mileageKm, prev, next, odoUnit) {
  const text = (r, adjective) => {
    const [article, noun] = KINDS[r.kind ?? 'refueling'];
    const word = adjective ? `${article === 'beim' ? 'späteren' : adjective} ` : '';
    return `${article} ${word}${noun} am ${fdate(r.date)} (${distText(r.mileageKm, odoUnit)}).`;
  };
  if (prev && mileageKm < prev.mileageKm) return `Hinweis: Kleiner als ${text(prev)}`;
  if (next && mileageKm > next.mileageKm) return `Hinweis: Größer als ${text(next, 'späteren')}`;
  return '';
}

// Alle datierten km-Stände aus Tankungen, Werkstattterminen und Ereignissen.
export const toReadings = (refuelings, visits, events) =>
  [['refueling', refuelings], ['visit', visits], ['event', events]].flatMap(([kind, rows]) =>
    (rows ?? []).filter(r => r.mileageKm != null).map(r => ({ kind, id: r.id, date: r.date, mileageKm: r.mileageKm })));

// Mehr als 2000 km Sockel plus 1000 km je Tag ist eher ein Tippfehler.
const implausible = (km, days) => km > 2000 + 1000 * Math.max(1, days);

// Nicht blockierender Hinweis für Ereignisse und Werkstatttermine; '' = plausibel.
// self = der bearbeitete Eintrag {kind, id}, currentKm = aktueller Stand des Fahrzeugs.
export function readingHint({ date, mileageKm }, readings, { self = null, currentKm = null, today = '', odoUnit = 'km' } = {}) {
  if (!date || mileageKm == null) return '';
  const others = readings
    .filter(r => !(self && r.kind === self.kind && r.id === self.id))
    .sort((a, b) => a.date.localeCompare(b.date) || a.mileageKm - b.mileageKm);
  // Am selben Tag ist die Reihenfolge unbekannt, das zählt nicht als Widerspruch.
  const prev = others.filter(r => r.date < date).pop();
  const next = others.find(r => r.date > date);
  const hint = neighbourHint(mileageKm, prev, next, odoUnit);
  if (hint) return hint;
  const isNew = !self && date >= today;
  if (isNew && currentKm != null && mileageKm < currentKm - 0.5) {
    return `Hinweis: Kleiner als der aktuelle Stand (${distText(currentKm, odoUnit)}).`;
  }
  const base = others.filter(r => r.date <= date).pop()
    ?? (date >= today && currentKm != null ? { date, mileageKm: currentKm } : null);
  if (base && implausible(mileageKm - base.mileageKm, (Date.parse(date) - Date.parse(base.date)) / 864e5)) {
    return `Hinweis: Ungewöhnlich großer Sprung (+${distText(mileageKm - base.mileageKm, odoUnit)}). Bitte den Tachostand prüfen.`;
  }
  return '';
}
