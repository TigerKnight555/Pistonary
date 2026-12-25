import test from 'node:test';
import assert from 'node:assert/strict';
import { upcoming, brief, todoChip, todoToForm, toTodoInput, stepCar, swipeStep, odometer, costParts, perDistanceText } from './dashboard.js';

const entry = (name, o) => ({
  name, tracked: true, interval: { active: true }, status: 'ok', dueDate: '2027-01-01', dueKm: null,
  assumed: '', forecastDate: null, ...o,
});

test('upcoming sortiert nach Dringlichkeit und filtert', () => {
  const list = [
    entry('ohne', { dueDate: null, dueKm: 5000 }),
    entry('spät', { forecastDate: '2027-05-01' }),
    entry('früh', { forecastDate: '2027-01-01', status: 'soon' }),
    entry('sofort', { assumed: 'due', dueDate: null, status: 'overdue' }),
    entry('nicht überwacht', { tracked: false }),
    entry('inaktiv', { interval: { active: false } }),
    entry('nicht erfasst', { status: 'none' }),
    entry('ohne Fälligkeit', { dueDate: null }),
  ];
  assert.deepEqual(upcoming(list).map(e => e.name), ['sofort', 'früh', 'spät', 'ohne']);
  assert.equal(upcoming(list, 2).length, 2);
});

test('upcoming: Überfällige stehen immer vorn, danach nach Prognose oder Fälligkeit, sechs Einträge', () => {
  const list = [
    entry('bald', { forecastDate: '2027-01-10', dueDate: '2028-01-01', status: 'soon' }),
    entry('nur Datum', { dueDate: '2027-03-01' }),
    entry('überfällig ohne Prognose', { status: 'overdue', dueDate: null, dueKm: 100 }),
    entry('überfällig später fällig', { status: 'overdue', dueDate: '2030-01-01' }),
    entry('überfällig früh', { status: 'overdue', dueDate: '2026-05-01' }),
    entry('a', { forecastDate: '2027-02-01' }),
    entry('b', { forecastDate: '2027-04-01' }),
  ];
  assert.deepEqual(upcoming(list).map(e => e.name), [
    'überfällig früh', 'überfällig später fällig', 'überfällig ohne Prognose', 'bald', 'a', 'nur Datum',
  ]);
});

test('perDistanceText', () => {
  const plain = s => s.replace(/\u00a0/g, ' ');
  assert.equal(plain(perDistanceText(1234, 'km')), '12,34 € je 100 km');
  assert.equal(plain(perDistanceText(1000, 'mi')), '16,09 € je 100 mi');
  assert.equal(perDistanceText(null, 'km'), '');
  assert.equal(perDistanceText(undefined, 'km'), '');
});

test('brief zeigt alles Fällige und füllt auf drei auf', () => {
  const names = l => brief(l).map(e => e.name);
  const ok = ['a', 'b', 'c', 'd'].map(n => entry(n, {}));
  assert.deepEqual(names(ok), ['a', 'b', 'c']);
  assert.deepEqual(names([ok[0], entry('x', { status: 'soon' }), ok[1], ok[2]]), ['x', 'a', 'b']);
  const due = ['1', '2', '3', '4'].map(n => entry(n, { status: 'overdue' }));
  assert.deepEqual(names([...due, ...ok]), ['1', '2', '3', '4']);
});

test('todoChip', () => {
  assert.deepEqual(todoChip(null, '2026-12-22'), { status: 'none', text: 'offen' });
  assert.equal(todoChip('2026-12-22', '2026-12-22').status, 'overdue');
  assert.equal(todoChip('2027-01-21', '2026-12-22').status, 'soon');
  assert.equal(todoChip('2027-01-22', '2026-12-22').status, 'none');
});

test('Vormerkung Formular und Eingabe', () => {
  assert.deepEqual(toTodoInput(todoToForm(null)), { title: '', typeId: null, until: null, notes: '' });
  const t = { title: 'Bremsen', typeId: 9, until: '2027-01-01', notes: 'vorn' };
  assert.deepEqual(toTodoInput(todoToForm(t)), t);
});

test('stepCar und swipeStep', () => {
  const cars = [{ id: 1 }, { id: 2 }, { id: 3 }];
  assert.equal(stepCar(cars, 3, 1), 1);
  assert.equal(stepCar(cars, 1, -1), 3);
  assert.equal(swipeStep(-60, 5), 1);
  assert.equal(swipeStep(60, 5), -1);
  assert.equal(swipeStep(30, 0), 0);
  assert.equal(swipeStep(60, 90), 0);
});

test('odometer', () => {
  assert.deepEqual(odometer(52300.4, 'km'), { digits: ['0', '5', '2', '3', '0', '0'], label: '52.300 km' });
  assert.equal(odometer(160934.4, 'mi').label, '100.000 mi');
  assert.equal(odometer(null, 'km').digits.length, 6);
});

test('costParts lässt leere Anteile weg', () => {
  const parts = costParts({ months: 2, fuelCents: 3000, maintenanceCents: 0, eventsCents: 0, expensesCents: 0, fixedCents: 1000, totalCents: 4000 });
  assert.deepEqual(parts.map(p => [p.cents, p.share, p.perMonthCents]), [[3000, 75, 1500], [1000, 25, 500]]);
  const all = costParts({ months: 1, fuelCents: 1, maintenanceCents: 1, eventsCents: 1, expensesCents: 1, fixedCents: 0, totalCents: 4 });
  assert.deepEqual(all.map(p => p.label), ['Kraftstoff', 'Wartung', 'Ereignisse', 'Sonstige Kosten']);
});
