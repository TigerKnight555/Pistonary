import { test } from 'node:test';
import assert from 'node:assert/strict';
import { vehicleFacts, history, historyCents } from './mappe.js';

const car = { year: 1991, plate: 'B-PS 91', vin: 'JT1', powerPs: 132, engineCcm: 1587, fuel: 'Benzin', transmission: '', modelCode: '', engineCode: '4A-FE', colorName: 'Rot', colorCode: '3E5' };

test('vehicleFacts: nur Ausgefülltes, Kennzeichen und FIN abschaltbar', () => {
  const all = Object.fromEntries(vehicleFacts(car, { ids: true }));
  assert.equal(all['Leistung'], '132 PS (97 kW)');
  assert.equal(all['Farbe'], 'Rot, 3E5');
  assert.equal('Getriebe' in all, false);
  assert.equal(all['Kennzeichen'], 'B-PS 91');
  const text = JSON.stringify(vehicleFacts(car, { ids: false }));
  assert.equal(text.includes('B-PS') || text.includes('JT1') || text.includes('false'), false);
});

test('history: Termine und Ereignisse nach Datum, Summe', () => {
  const item = o => ({ typeKey: 'oil_change', label: 'Motoröl', title: '', oilSpec: '', oilLiters: null, oilNorm: '', tireSeason: null, notes: '', ...o });
  const visits = [
    { id: 1, date: '2026-01-02', mileageKm: 10, totalCents: 500, performedBy: 'shop', shop: 'Müller', notes: 'a', items: [item({ oilSpec: '5W-30', oilLiters: 4.5, notes: 'b' })], parts: [{ name: 'Filter', partNo: 'F-1' }, { name: '', partNo: '' }] },
    { id: 2, date: '2026-03-02', mileageKm: null, totalCents: 0, performedBy: 'self', shop: '', notes: '', items: [item({ typeKey: 'other', title: 'Auspuff' })], parts: [] },
  ];
  const events = [{ id: 1, date: '2026-02-01', mileageKm: 20, costCents: null, type: 'accident', title: 'Kratzer', description: 'Tür', notes: '' }];
  const rows = history(visits, events);
  assert.deepEqual(rows.map(r => r.key), ['v2', 'e1', 'v1']);
  assert.equal(rows[0].works[0].label, 'Auspuff');
  assert.deepEqual([rows[1].by, rows[1].works[0].detail], ['Unfall / Schaden', 'Tür']);
  assert.deepEqual([rows[2].by, rows[2].works[0].detail, rows[2].parts, rows[2].notes], ['Müller', '5W-30, 4,5 L', 'Filter (F-1)', 'a\nb']);
  assert.equal(historyCents(rows), 500);
});
