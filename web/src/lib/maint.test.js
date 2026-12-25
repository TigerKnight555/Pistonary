import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  remainText, span, visitForm, toVisitInput, totalCents, filterVisits, lastParts,
  settingForm, toSettingInput, intervalKmFromForm, toTypeInput,
  withLastOil, maintSections, visitChoices, splitTargets, assignType, mergeForm, trackedSelection, listedType, visitHints,
} from './maint.js';

const entry = (over = {}) => ({
  type: { id: 1, key: 'oil_change', label: 'Ölwechsel' }, tracked: true, status: 'ok', count: 1,
  remainingDays: null, remainingKm: null, note: '', ...over,
});

test('span und remainText', () => {
  assert.equal(span(1), '1 Tag');
  assert.equal(span(400), '1 Jahr 1 Mon.');
  assert.deepEqual([359, 360, 364, 365, 724, 725, 729, 730].map(span),
    ['11 Monaten', '1 Jahr', '1 Jahr', '1 Jahr', '1 Jahr 11 Mon.', '2 Jahren', '2 Jahren', '2 Jahren']);
  assert.equal(remainText(entry({ remainingDays: 95, remainingKm: 2400 }), 'km'), 'in 3 Monaten oder noch 2.400 km');
  assert.equal(remainText(entry({ remainingDays: -14 }), 'km'), 'seit 14 Tagen überfällig');
  assert.equal(remainText(entry({ remainingDays: 0, remainingKm: -100 }), 'km'), 'heute fällig oder 100 km drüber');
  assert.equal(remainText(entry({ status: 'none', count: 0 }), 'km'), 'Noch nicht erfasst');
  assert.equal(remainText(entry(), 'km'), 'Kein Intervall hinterlegt');
});

const input = {
  date: '2026-01-02', mileageKm: 12345.678, performedBy: 'shop', shop: 'ATU', laborCents: 1999, invoice: 'R-1', notes: 'n',
  items: [
    { typeId: 1, title: '', costCents: 2029, tireSeason: null, tireSetId: null, oilSpec: '5W-30', oilLiters: 4.5, oilNorm: 'VW 504 00', dueDate: '2027-01-02', dueKm: 27345.1, notes: 'x' },
    { typeId: 9, title: 'Dichtung', costCents: null, tireSeason: null, tireSetId: null, oilSpec: '', oilLiters: null, oilNorm: '', dueDate: null, dueKm: null, notes: '' },
    { typeId: 9, title: 'Schraube', costCents: 0, tireSeason: null, tireSetId: null, oilSpec: '', oilLiters: null, oilNorm: '', dueDate: null, dueKm: null, notes: '' },
  ],
  parts: [{ name: 'Ölfilter', partNo: 'X1', priceCents: 557 }],
};
const keys = { 1: 'oil_change', 9: 'other' };
const visit = { id: 7, ...input, items: input.items.map(i => ({ ...i, typeKey: keys[i.typeId], label: keys[i.typeId] })) };
const entries = [entry(), entry({ type: { id: 2, key: 'brakes', label: 'Bremsen' } })];

for (const unit of ['km', 'mi']) {
  test(`Termin unverändert speichern (${unit})`, () => {
    const f = visitForm({ visit, entries, unit, today: '2026-12-22' });
    assert.deepEqual(toVisitInput(f, unit), input);
    assert.equal(totalCents(input), 4585);
  });
}

test('neuer Termin: Vorauswahl, Einheit, Selbermachen', () => {
  const f = visitForm({ visit: null, entries, unit: 'mi', today: '2026-12-22', currentKm: 1000, preTypeId: 2 });
  assert.deepEqual(f.positions.map(p => [p.typeId, p.on]), [[2, true], [1, false]]);
  assert.equal(toVisitInput(f, 'mi').mileageKm, 1000);
  f.mileage = '100';
  f.labor = '5';
  const out = toVisitInput(f, 'mi');
  assert.ok(Math.abs(out.mileageKm - 160.9344) < 1e-9);
  assert.equal(out.laborCents, null);
});

test('Filter und Teile vom letzten Mal', () => {
  const visits = [visit];
  assert.equal(filterVisits(visits, 'x1', null).length, 1);
  assert.equal(filterVisits(visits, 'dichtung', 1).length, 1);
  assert.equal(filterVisits(visits, '', 2).length, 0);
  assert.equal(filterVisits(visits, 'bosch', null).length, 0);
  assert.equal(lastParts(visits, [1], null).parts.length, 1);
  assert.equal(lastParts(visits, [1], null, [{ name: 'Ölfilter' }]).parts.length, 0);
  assert.equal(lastParts(visits, [1], 7), null);
});

test('Intervall-Einstellung behält unveränderte Meilen-Werte', () => {
  const e = entry({ trackedOwn: true, interval: { km: 15000, months: 12, custom: true, active: true }, unrecorded: { own: null } });
  assert.deepEqual(toSettingInput(settingForm(e, 'mi'), e, 'mi'), {
    tracked: true, intervalCustom: true, intervalKm: 15000, intervalMonths: 12, active: true, unrecorded: null,
  });
  assert.equal(toSettingInput({ ...settingForm(e, 'km'), custom: false }, e, 'km').intervalKm, null);
  assert.equal(intervalKmFromForm('1000', 'mi'), 1609);
  assert.deepEqual(toTypeInput({ label: ' Heizung ', km: '', months: '24' }, 'km'), { label: 'Heizung', intervalKm: null, intervalMonths: 24 });
});

test('Beleg-/Rechnungsnr. wird auch bei Selbermachen gesendet', () => {
  const f = visitForm({ visit: { ...visit, performedBy: 'self' }, entries, unit: 'km', today: '2026-12-22' });
  f.invoice = ' B-7 ';
  assert.equal(toVisitInput(f, 'km').invoice, 'B-7');
});

test('Intervall speichern friert die Standardauswahl nicht ein', () => {
  const e = entry({ trackedOwn: null, interval: { km: null, months: 12, custom: false, active: true }, unrecorded: { own: null } });
  assert.equal(toSettingInput(settingForm(e, 'km'), e, 'km').tracked, null);
});

test('mergeForm behält ungespeicherte Änderungen', () => {
  const before = { custom: false, km: 10, months: 12, active: true, unrecorded: '' };
  const current = { ...before, active: false, unrecorded: 'due' };
  const after = { ...before, km: 20, months: 24 };
  assert.deepEqual(mergeForm(current, before, after), { custom: false, km: 20, months: 24, active: false, unrecorded: 'due' });
});

test('Artenauswahl: nur Änderungen senden, unpassende ausblenden', () => {
  const t = (id, over) => entry({ type: { id, key: 'x' }, tracked: false, count: 0, applicable: true, ...over });
  const list = [t(1, { tracked: true }), t(2), t(3, { tracked: true, count: 2 }), t(4, { applicable: false })];
  assert.equal(trackedSelection(list, { 1: true, 2: false, 3: true, 4: false }), null);
  assert.deepEqual(trackedSelection(list, { 1: false, 2: true, 3: false }), [2]);
  assert.deepEqual(list.filter(listedType).map(e => e.type.id), [1, 2, 3]);
});

test('Bremsen: Sammelart zuordnen, Auswahl zum Antippen', () => {
  const t = (id, key, over) => ({ type: { id, key, label: key }, tracked: true, applicable: true, status: 'ok', count: 0, ...over });
  const entries = [t(1, 'brake_pads', { count: 1, applicable: false }), t(2, 'brake_pads_front'), t(3, 'drum_brakes_rear', { tracked: false }),
    t(4, 'battery', { status: 'soon' }), t(9, 'other', { tracked: false })];
  const old = { ...visit, items: [{ typeId: 1, typeKey: 'brake_pads', label: 'Alt', costCents: 500 }], parts: [] };
  const f = visitForm({ visit: old, entries, unit: 'km', today: '2026-12-22' });
  const types = entries.map(e => e.type);
  assert.deepEqual(splitTargets(f.positions[0], f.positions, types).map(x => x.id), [2, 3]);
  assignType(f.positions, f.positions[0], types[1]);
  assert.deepEqual(toVisitInput(f, 'km').items.map(i => [i.typeId, i.costCents]), [[2, 500]]);
  assert.equal(f.positions.filter(p => p.typeId === 2).length, 1);
  const c = visitChoices(entries, f.positions);
  assert.deepEqual([c.main.map(e => e.type.id), c.more.map(e => e.type.id)], [[4, 9], [3]]);
});

test('Öl vom letzten Ölwechsel', () => {
  const f = visitForm({ visit: null, entries, unit: 'km', today: '2026-12-22', preTypeId: 1, visits: [visit] });
  assert.deepEqual([f.positions[0].oilSpec, f.positions[0].oilLiters, f.positions[0].oilNorm], ['5W-30', 4.5, 'VW 504 00']);
  assert.equal(withLastOil({ typeKey: 'battery', oilSpec: '' }, [visit]).oilSpec, '');
  assert.equal(withLastOil({ typeKey: 'oil_change', oilSpec: '' }, []).oilSpec, '');
});

test('Hinweise im Termin', () => {
  assert.deepEqual(visitHints({ date: '2026-12-22', mileageKm: 5 }, '2026-12-22'), []);
  assert.deepEqual(visitHints({ date: '2026-12-23', mileageKm: null }, '2026-12-22'),
    ['Ohne Tachostand gibt es keine Fälligkeit nach Kilometern.', 'Das Datum liegt in der Zukunft.']);
});

test('visitForm: Vormerkung ohne Art wählt „Sonstiges“ vor und übernimmt den Titel', () => {
  const entries = [
    { type: { id: 1, key: 'oil_change', label: 'Ölwechsel' }, tracked: true },
    { type: { id: 22, key: 'other', label: 'Sonstiges' }, tracked: false },
  ];
  // wie auf dem Dashboard: preTypeId ist die (fehlende) Art der Vormerkung
  const todo = { title: 'Rost', notes: 'Schweller', typeId: null };
  const f = visitForm({ visit: null, entries, unit: 'km', today: '2026-12-22', preTypeId: todo.typeId, todo });
  assert.equal(f.notes, 'Rost\nSchweller');
  assert.deepEqual(f.positions.map(p => [p.typeId, p.on, p.title]), [[22, true, 'Rost'], [1, false, '']]);
  // ohne Vormerkung bleibt nichts vorausgewählt
  assert.deepEqual(visitForm({ visit: null, entries, unit: 'km', today: '2026-12-22' }).positions.map(p => p.on), [false]);
});

test('Abschnitte der Wartungsseite', () => {
  const e = (id, status, count = 1, tracked = true) => ({ id, status, count, tracked });
  const s = maintSections([e(1, 'ok'), e(2, 'soon'), e(3, 'overdue'), e(4, 'none', 0), e(5, 'none', 2), e(6, 'overdue', 1, false)]);
  assert.deepEqual([s.due, s.fine, s.open].map(l => l.map(x => x.id)), [[3, 2], [1, 5], [4]]);
});

test('visitForm: Eintrag aus „Andere Kosten“ wird zum Termin', () => {
  const t = (id, key) => ({ type: { id, key, label: key }, tracked: false });
  const entries = [t(1, 'oil_change'), t(22, 'other')];
  const event = { id: 5, title: 'Auspuff', type: 'repair', date: '2026-08-15', mileageKm: 160.9344, costCents: 18000, description: 'geschweißt', notes: 'n' };
  const move = e => toVisitInput(visitForm({ visit: null, event: e, entries, unit: 'mi', today: '2026-12-25' }), 'mi');
  const v = move(event);
  assert.deepEqual([v.date, v.mileageKm, v.notes], ['2026-08-15', 160.9344, 'geschweißt\nn']);
  assert.deepEqual(v.items.map(i => [i.typeId, i.title, i.costCents]), [[22, 'Auspuff', 18000]]);
  const oil = move({ ...event, type: 'engine_oil', costCents: null });
  assert.deepEqual(oil.items.map(i => [i.typeId, i.title, i.costCents]), [[1, '', null]]);
  assert.equal(oil.notes, 'Auspuff\ngeschweißt\nn');
});
