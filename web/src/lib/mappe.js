// Inhalt der Fahrzeugmappe (rein, ohne DOM).
import { EVENT_TYPES } from './costs.js';
import { SEASONS, itemLabel, performer } from './maint.js';
import { num } from './format.js';

export const DEFAULTS = { due: true, ids: true, costs: false, notes: false };

const facts = rows => rows.filter(([, v]) => v !== '' && v != null);

export const vehicleFacts = (car, { ids }) => facts([
  ['Baujahr', car.year],
  ['Kennzeichen', ids && car.plate],
  ['Fahrzeug-Identnummer (FIN)', ids && car.vin],
  ['Leistung', car.powerPs ? `${num(car.powerPs)} PS (${num(car.powerPs * 0.73549875)} kW)` : null],
  ['Hubraum', car.engineCcm ? `${num(car.engineCcm)} cm³` : null],
  ['Kraftstoff', car.fuel],
  ['Getriebe', car.transmission],
  ['Modellcode', car.modelCode],
  ['Motorcode', car.engineCode],
  ['Farbe', [car.colorName, car.colorCode].filter(Boolean).join(', ')],
].map(([k, v]) => [k, v === false ? null : v]));

const oil = i => [i.oilSpec, i.oilLiters ? `${num(i.oilLiters, 1)} L` : '', i.oilNorm].filter(Boolean).join(', ');
const part = p => (p.partNo ? `${p.name} (${p.partNo})` : p.name);

// Termine und Ereignisse (Reparatur, Umbau, Schaden) als eine Historie, neueste zuerst.
export function history(visits, events) {
  const rows = [
    ...visits.map(v => ({
      key: `v${v.id}`, date: v.date, mileageKm: v.mileageKm, cents: v.totalCents || null, by: performer(v),
      works: v.items.map(i => ({ label: itemLabel(i), detail: [oil(i), SEASONS[i.tireSeason]].filter(Boolean).join(', ') })),
      parts: v.parts.filter(p => p.name).map(part).join(', '),
      notes: [v.notes, ...v.items.map(i => i.notes)].filter(Boolean).join('\n'),
    })),
    ...events.map(e => ({
      key: `e${e.id}`, date: e.date, mileageKm: e.mileageKm, cents: e.costCents, by: EVENT_TYPES[e.type] ?? '',
      works: [{ label: e.title, detail: e.description }], parts: '', notes: e.notes,
    })),
  ];
  return rows.sort((a, b) => b.date.localeCompare(a.date) || (b.mileageKm ?? 0) - (a.mileageKm ?? 0));
}

export const historyCents = rows => rows.reduce((sum, r) => sum + (r.cents ?? 0), 0);
