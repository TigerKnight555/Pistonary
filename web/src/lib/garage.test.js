import { test } from 'node:test';
import assert from 'node:assert/strict';
import { carTab, carTabPath, tireForm, toTireInput, openSuggestions, valueSummary, chartPoints, suggestedTireSet, replacedSet, leaveCarText } from './garage.js';
import { serialQueue } from './queue.js';
import { visitForm, toVisitInput, effectiveTireSet } from './maint.js';

test('Tabs: neues Fahrzeug nur Details, Unbekanntes führt dorthin', () => {
  assert.equal(carTab('new', 'reifen'), 'details');
  assert.equal(carTab('3', 'reifen'), 'reifen');
  assert.equal(carTab('3', 'quatsch'), 'details');
  assert.equal(carTab('3', undefined), 'details');
  assert.equal(carTabPath(3, 'details'), '/cars/3');
  assert.equal(carTabPath(3, 'fin'), '/cars/3/fin');
});

test('Reifensatz: unverändertes Speichern verschiebt die Meilen nicht', () => {
  const set = {
    name: 'W', season: 'winter', size: '', brand: '', dot: '2319', treadMm: 5.5, treadDate: '2026-10-01',
    storage: 'Keller', kmBefore: 1234.5678, notes: '',
  };
  assert.deepEqual(toTireInput(tireForm(set, 'mi', '2026-12-01'), 'mi'), set);
});

test('Reifensatz: ohne Profil kein Messdatum', () => {
  const input = toTireInput({ ...tireForm(null, 'km', '2026-12-01'), name: 'S' }, 'km');
  assert.equal(input.treadDate, null);
  assert.equal(input.treadMm, null);
  assert.equal(input.kmBefore, null);
});

test('Vorschläge ohne Doppelte, unabhängig von der Schreibweise', () => {
  const list = openSuggestions([{ name: 'abs' }]);
  assert.ok(!list.includes('ABS') && list.includes('Klimaanlage'));
});

test('Wert: ohne Angaben keine Schätzung', () => {
  assert.deepEqual(valueSummary(100, 50, []), { latest: null, changeCents: null, netCents: null });
  const s = valueSummary(1000, 500, [{ valueCents: 1200 }]);
  assert.equal(s.changeCents, 200);
  assert.equal(s.netCents, 300);
  assert.equal(valueSummary(null, 500, [{ valueCents: 1 }]).netCents, null);
});

test('Wertverlauf erst ab zwei Werten, x nach Datum', () => {
  assert.equal(chartPoints([{ id: 1, date: '2026-01-01', valueCents: 1 }], 100, 50), null);
  const c = chartPoints([{ id: 2, date: '2026-03-01', valueCents: 200 }, { id: 1, date: '2026-01-01', valueCents: 100 }], 100, 50, 10);
  assert.deepEqual(c.points.map(p => [p.x, p.y]), [[10, 40], [90, 10]]);
  assert.equal(chartPoints([{ id: 1, date: '2026-01-01', valueCents: 1 }, { id: 2, date: '2026-01-01', valueCents: 1 }], 100, 50, 10).points[0].y, 25);
});

test('Termin: Vorschlag nur beim ungewählten Reifenwechsel', () => {
  assert.equal(effectiveTireSet({ typeKey: 'tire_change', tireSetId: null }, 7), 7);
  assert.equal(effectiveTireSet({ typeKey: 'tire_change', tireSetId: '' }, 7), null);
  assert.equal(effectiveTireSet({ typeKey: 'tire_replacement', tireSetId: null }, 7), null);
  assert.equal(effectiveTireSet({ typeKey: 'tire_replacement', tireSetId: 3 }, 7), 3);
  assert.equal(effectiveTireSet({ typeKey: 'oil_change', tireSetId: 3 }, 7), null);
});

test('Termin bearbeiten behält den Satz und schlägt keinen vor', () => {
  const visit = {
    date: '2026-04-01', mileageKm: null, performedBy: 'self', shop: '', laborCents: null, invoice: '', notes: '', parts: [],
    items: [{ typeId: 1, typeKey: 'tire_change', label: 'R', tireSeason: 'summer', tireSetId: 4 },
      { typeId: 2, typeKey: 'tire_replacement', label: 'E' }],
  };
  const items = toVisitInput(visitForm({ visit, entries: [], unit: 'km', today: '2026-05-01' }), 'km', 9).items;
  assert.deepEqual(items.map(i => i.tireSetId), [4, null]);
});

test('Reifenvorschlag nicht für Termine vor dem letzten Wechsel', () => {
  const tires = { suggestedId: 4, lastChangeDate: '2026-10-01' };
  assert.equal(suggestedTireSet(tires, '2026-10-01'), 4);
  assert.equal(suggestedTireSet(tires, '2026-09-30'), null);
  assert.equal(suggestedTireSet({ suggestedId: 4, lastChangeDate: null }, '2020-01-01'), 4);
  assert.equal(suggestedTireSet(null, '2026-10-01'), null);
});

test('Neue Reifen: nur neu zugeordnete Sätze werden nachgefragt, Werte leer', () => {
  const sets = [{ id: 1, name: 'S', dot: '1018', treadMm: 2, treadDate: '2024-01-01', kmBefore: 5 }];
  const input = { date: '2026-05-01', items: [{ typeId: 2, tireSetId: 1 }] };
  const keys = { 2: 'tire_replacement' };
  assert.deepEqual(replacedSet(input, keys, null, sets), { ...sets[0], dot: '', treadMm: null, treadDate: '2026-05-01' });
  assert.equal(replacedSet(input, keys, { items: [{ typeKey: 'tire_replacement', tireSetId: 1 }] }, sets), null);
  assert.equal(replacedSet(input, { 2: 'tire_change' }, null, sets), null);
});

test('Warteschlange: nacheinander, Ruhemeldung erst am Ende, Fehler blockieren nicht', async () => {
  const log = [];
  const queue = serialQueue(() => log.push('idle'));
  const a = queue.run(async () => { await new Promise(r => setTimeout(r, 5)); log.push('a'); throw new Error('x'); });
  const b = queue.run(async () => log.push('b'));
  assert.equal(queue.busy, true);
  await assert.rejects(a);
  await b;
  assert.deepEqual(log, ['a', 'b', 'idle']);
  assert.equal(queue.busy, false);
});

test('Rückfrage beim Verlassen nur mit ungespeicherten Änderungen', () => {
  const details = { details: true };
  assert.equal(leaveCarText('3', '/garage', {}), '');
  assert.match(leaveCarText('3', '/garage', details), /unter „Details“ verwerfen/);
  assert.match(leaveCarText('3', null, { details: true, fin: true }), /„Details“ und „Fahrzeugdaten \(FIN\)“/);
  // Tabs desselben Fahrzeugs ja, anderes Fahrzeug mit gleichem Anfang nein.
  assert.equal(leaveCarText('3', '/cars/3/reifen', details), '');
  assert.equal(leaveCarText('3', '/cars/3', details), '');
  assert.notEqual(leaveCarText('3', '/cars/31', details), '');
  assert.notEqual(leaveCarText('new', '/cars/3', details), '');
});

test('leaveCarText fragt vor der Fahrzeugmappe nach', () => {
  assert.equal(leaveCarText('3', '/cars/3/reifen', { details: true }), '');
  assert.match(leaveCarText('3', '/cars/3/mappe', { details: true }), /verwerfen/);
});
