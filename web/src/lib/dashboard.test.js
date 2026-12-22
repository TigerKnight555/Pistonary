import test from 'node:test';
import assert from 'node:assert/strict';
import { upcoming, statusSummary, todoChip, todoToForm, toTodoInput, stepCar, swipeStep, odometer, costParts } from './dashboard.js';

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

test('statusSummary zählt überwachte Arten', () => {
  const s = statusSummary([entry('a', {}), entry('b', { status: 'soon' }), entry('c', { tracked: false, status: 'overdue' })]);
  assert.deepEqual(s.counts, { overdue: 0, soon: 1, ok: 1, none: 0 });
  assert.equal(s.worst, 'soon');
  assert.equal(s.title, 'Wartung bald fällig');
  assert.equal(statusSummary([]).title, 'Keine Wartungsarten ausgewählt');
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
  const parts = costParts({ months: 2, fuelCents: 3000, maintenanceCents: 0, fixedCents: 1000, totalCents: 4000 });
  assert.deepEqual(parts.map(p => [p.cents, p.share, p.perMonthCents]), [[3000, 75, 1500], [1000, 25, 500]]);
});
