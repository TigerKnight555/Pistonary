import { test } from 'node:test';
import assert from 'node:assert/strict';
import { eur, num, parseDecimal, toCents, ps2kw, kw2ps, kmToOdo, odoToKm, powerText, fuelColor, mileageLabelMi, switchOdo, odoHint } from './format.js';
import { toRefuelInput } from './refuel.js';
import { toEventInput, eventForm } from './costs.js';
import { visitForm, toVisitInput } from './maint.js';

test('eur formatiert Cent-Beträge deutsch', () => {
  assert.equal(eur(123450), '1.234,50 €');
  assert.equal(eur(null), '0,00 €');
});

test('num', () => {
  assert.equal(num(1234.5, 1), '1.234,5');
  assert.equal(num(null), '–');
});

test('parseDecimal akzeptiert Komma und Zahlen', () => {
  assert.equal(parseDecimal('12,5'), 12.5);
  assert.equal(parseDecimal(7), 7);
  assert.equal(parseDecimal(''), null);
  assert.equal(parseDecimal(null), null);
  assert.equal(parseDecimal('abc'), null);
});

test('toCents rundet auf ganze Cent', () => {
  assert.equal(toCents('19,99'), 1999);
  assert.equal(toCents(''), null);
});

test('PS und kW', () => {
  assert.equal(ps2kw(132), 97);
  assert.equal(kw2ps(97), 132);
});

test('Tacho in Meilen wird exakt in km gespeichert', () => {
  assert.equal(kmToOdo(160934.4, 'mi'), 100000);
  assert.equal(kmToOdo(1234.567, 'km'), 1234.57);
  assert.equal(kmToOdo(null, 'km'), null);
  assert.ok(Math.abs(odoToKm(100000, 'mi') - 160934.4) < 1e-6);
  assert.equal(odoToKm(null, 'mi'), null);
});

test('unveränderter Tachowert behält den alten km-Wert (keine Rundungsdrift)', () => {
  const old = 12345.678;
  assert.equal(odoToKm(kmToOdo(old, 'mi'), 'mi', old), old);
  assert.notEqual(odoToKm(9999, 'mi', old), old);
});

test('powerText und fuelColor', () => {
  assert.equal(powerText({ powerPs: 132, powerUnit: 'PS' }), '132 PS');
  assert.equal(powerText({ powerPs: 132, powerUnit: 'kW' }), '97 kW');
  assert.equal(powerText({ powerPs: null, powerUnit: 'PS' }), '–');
  assert.equal(fuelColor('Diesel'), 'var(--muted)');
  assert.equal(fuelColor('Wasserstoff'), 'var(--text)');
});

test('fdate: ISO zu deutschem Datum', async () => {
  const { fdate } = await import('./format.js');
  assert.equal(fdate('2026-01-10'), '10.01.2026');
  assert.equal(fdate(''), '–');
});

test('mileageLabelMi: Fahrleistung in Meilen', () => {
  assert.equal(mileageLabelMi(1609.344, 'month'), 'Ø 1.000 mi/Monat');
  assert.equal(mileageLabelMi(16093.44, 'year'), 'Ø 10.000 mi/Jahr');
  assert.equal(mileageLabelMi(null, ''), '');
});

test('Einheitenwechsel: Vorbelegtes wird umgerechnet, Getipptes bleibt stehen', () => {
  assert.equal(switchOdo(160934.4, 'km', 'mi', 160934.4), 100000);
  assert.equal(switchOdo(100000, 'mi', 'km', 160934.4), 160934.4);
  assert.equal(switchOdo('100500', 'km', 'mi', 160934.4), '100500');
  assert.equal(switchOdo('62000', 'km', 'mi'), '62000');
  assert.equal(switchOdo('', 'km', 'mi', 5), '');
});

test('Umgerechneter Wert erscheint, sobald Meilen im Spiel sind', () => {
  assert.equal(odoHint('100', 'km', 'km'), '');
  assert.equal(odoHint('', 'mi', 'km'), '');
  assert.equal(odoHint('1000', 'mi', 'km'), '= 1.609,3 km');
  assert.equal(odoHint('1609,344', 'km', 'mi'), '= 1.000,0 mi');
});

test('Gewählte Einheit gilt vor der des Fahrzeugs, bei allen drei Formularen', () => {
  const refuel = { date: '2026-01-01', mileage: '1000', liters: '1', total: '1', grade: '', station: '', notes: '' };
  assert.equal(toRefuelInput({ ...refuel, odo: 'mi' }, 'km').mileageKm, 1609.344);
  assert.equal(toRefuelInput({ ...refuel, odo: 'km' }, 'mi').mileageKm, 1000);
  assert.equal(toRefuelInput(refuel, 'mi').mileageKm, 1609.344);
  const event = { ...eventForm(null, 'km', '2026-01-01'), mileage: '1000', odo: 'mi' };
  assert.equal(toEventInput(event, 'km').mileageKm, 1609.344);
  const visit = { ...visitForm({ visit: null, entries: [], unit: 'km', today: '2026-01-01' }), mileage: '1000', odo: 'mi' };
  assert.equal(toVisitInput(visit, 'km').mileageKm, 1609.344);
});

test('Zeile aus vorausgefüllten Angaben', async () => {
  const { summary } = await import('./format.js');
  assert.equal(summary('2026-12-25', '2026-12-25', 'Super E10', ' '), 'Heute · Super E10');
  assert.equal(summary('2026-12-01', '2026-12-25', null), '01.12.2026');
  assert.equal(summary('', '2026-12-25'), 'Ohne Datum');
});
