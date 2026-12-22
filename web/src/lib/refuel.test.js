import { test } from 'node:test';
import assert from 'node:assert/strict';
import { recalc, toRefuelInput, validateRefuel, refuelToForm, refuelHint, readingHint, toReadings } from './refuel.js';

test('recalc: Gesamtpreis aus Liter und Literpreis', () => {
  const f = { liters: '40', ppl: '1,5', total: '' };
  recalc(f, ['p', 'ppl', 'l'], 'l');
  assert.equal(f.total, '60.00');
});

test('recalc: ältester Wert wird berechnet', () => {
  const f = { liters: '40', ppl: '', total: '60' };
  const order = recalc(f, ['ppl', 'l', 'p'], 'p');
  assert.equal(f.ppl, '1.500');
  assert.deepEqual(order, ['ppl', 'l', 'p']);
});

test('toRefuelInput: Meilen werden zu km, unveränderter Stand bleibt', () => {
  const f = { date: '2026-01-01', mileage: '1000', liters: '10', total: '15,5', partial: false, missed: true, grade: ' E10 ', station: '', notes: '' };
  const i = toRefuelInput(f, 'mi');
  assert.equal(i.priceCents, 1550);
  assert.ok(Math.abs(i.mileageKm - 1609.344) < 1e-6);
  assert.equal(i.grade, 'E10');
  const f2 = refuelToForm({ date: '2026-01-01', mileageKm: 1609.344, liters: 10, priceCents: 1550, partial: false, missed: false, grade: '', station: '', notes: '' }, 'mi');
  assert.equal(f2.mileage, 1000);
  assert.equal(toRefuelInput({ ...f2, mileage: String(f2.mileage) }, 'mi', 1609.344).mileageKm, 1609.344);
});

test('validateRefuel', () => {
  assert.match(validateRefuel({ date: '', mileageKm: 1, liters: 1, priceCents: 1 }), /Datum/);
  assert.match(validateRefuel({ date: 'x', mileageKm: null, liters: 1, priceCents: 1 }), /Kilometerstand/);
  assert.match(validateRefuel({ date: 'x', mileageKm: 1, liters: null, priceCents: 1 }), /zwei/);
  assert.equal(validateRefuel({ date: 'x', mileageKm: 1, liters: 1, priceCents: 0 }), '');
});

test('refuelHint: doppelt, kleiner als vorher, größer als später', () => {
  const rs = [
    { id: 1, date: '2026-01-01', mileageKm: 1000 },
    { id: 2, date: '2026-02-01', mileageKm: 2000 },
  ];
  const h = (date, mileageKm, id = null, unit = 'km') => refuelHint({ date, mileageKm }, rs, id, unit);
  assert.match(h('2026-01-01', 1000.2), /gibt es schon/);
  assert.match(h('2026-01-15', 900), /Kleiner als bei der Tankung am 01\.01\.2026 \(1\.000 km\)/);
  assert.match(h('2026-01-15', 2500), /Größer als bei der späteren Tankung am 01\.02\.2026/);
  assert.match(h('2026-01-15', 500, null, 'mi'), /621 mi/);
  assert.equal(h('2026-01-15', 1500), '');
  assert.equal(h('2026-01-01', 1000, 1), '');
  assert.equal(h('', 1000), '');
  assert.equal(h('2026-01-15', null), '');
});

const readings = toReadings(
  [{ id: 1, date: '2026-01-01', mileageKm: 1000 }],
  [{ id: 1, date: '2026-03-01', mileageKm: 3000 }],
  [{ id: 1, date: '2026-02-01', mileageKm: 2000 }, { id: 2, date: '2026-02-02', mileageKm: null }],
);
const hintFor = (date, mileageKm, opts = {}) =>
  readingHint({ date, mileageKm }, readings, { today: '2026-12-22', currentKm: 3000, ...opts });

test('toReadings: nur Einträge mit Tachostand', () => {
  assert.deepEqual(readings.map(r => `${r.kind}:${r.id}`), ['refueling:1', 'visit:1', 'event:1']);
});

test('readingHint: Nachbarn aus allen Quellen', () => {
  assert.match(hintFor('2026-02-15', 1500), /Kleiner als beim Ereignis am 01\.02\.2026 \(2\.000 km\)/);
  assert.match(hintFor('2026-02-15', 3500), /Größer als beim späteren Werkstatttermin am 01\.03\.2026/);
  assert.match(hintFor('2025-12-01', 1200), /Größer als bei der späteren Tankung am 01\.01\.2026/);
  assert.equal(hintFor('2026-02-15', 2500), '');
  assert.equal(hintFor('2026-02-01', 1999), '');
  assert.equal(hintFor('', 1), '');
  assert.equal(hintFor('2026-02-15', null), '');
});

test('readingHint: aktueller Stand nur für neue Einträge ab heute', () => {
  const opts = { currentKm: 8000 };
  assert.match(hintFor('2026-12-22', 5000, opts), /Kleiner als der aktuelle Stand \(8\.000 km\)/);
  assert.equal(hintFor('2026-12-22', 8000, opts), '');
  assert.equal(hintFor('2026-12-22', 5000, { ...opts, self: { kind: 'event', id: 9 } }), '');
  assert.equal(hintFor('2026-12-22', 8000, { currentKm: null }), '');
});

test('readingHint: unplausibler Sprung', () => {
  assert.match(hintFor('2026-03-03', 30000, { currentKm: null }), /großer Sprung.*\+27\.000 km/);
  assert.equal(hintFor('2026-09-01', 30000, { currentKm: null }), '');
  // Ohne früheren Eintrag zählt für heute der aktuelle Stand.
  assert.match(readingHint({ date: '2026-12-22', mileageKm: 150000 }, [], { today: '2026-12-22', currentKm: 15000 }), /Sprung/);
});

test('readingHint: der bearbeitete Eintrag zählt nicht, Meilen-Anzeige', () => {
  assert.equal(hintFor('2026-02-01', 1500, { self: { kind: 'event', id: 1 } }), '');
  assert.match(hintFor('2026-02-15', 1500, { odoUnit: 'mi' }), /1\.243 mi/);
});
