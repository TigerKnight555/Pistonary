import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  costForm, toEventInput, toExpenseInput, validateEvent, validateExpense, kindOptions, mergeEntries, groups,
  categories, filterEntries, sortEntries, sumCents, hasYearData, validFilter } from './costs.js';

test('unverändertes Speichern lässt Meilen und Cent unverändert', () => {
  const e = {
    title: 'Unfall', type: 'accident', date: '2026-01-02', mileageKm: 12345.678, costCents: 1999,
    description: 'd', notes: 'n',
  };
  assert.deepEqual(toEventInput(costForm({ ...e, kind: 'event' }, 'mi', ''), 'mi', e.mileageKm), e);
  const empty = { ...e, mileageKm: null, costCents: null };
  assert.deepEqual(toEventInput(costForm({ ...empty, kind: 'event' }, 'km', ''), 'km', null), empty);
  const x = { date: '2026-01-02', description: 'Parken', category: '', amountCents: 57, notes: '' };
  assert.deepEqual(toExpenseInput(costForm({ ...x, kind: 'expense' }, 'km', '')), x);
});

test('neue Formulare und Prüfung', () => {
  const f = costForm(null, 'km', '2026-12-22');
  assert.equal(f.date, '2026-12-22');
  assert.equal(f.type, 'expense');
  assert.equal(validateEvent(toEventInput(f, 'km')), 'Bitte einen Titel angeben.');
  const x = toExpenseInput({ ...f, title: 'a' });
  assert.equal(validateExpense(x), 'Bitte einen Betrag angeben.');
  assert.equal(validateExpense({ ...x, amountCents: 0 }), '');
});

test('kindOptions: alte Typen nur für vorhandene Einträge', () => {
  const keys = item => kindOptions(item).map(([k]) => k);
  assert.deepEqual(keys(null), ['expense', 'modification', 'accident', 'other']);
  assert.deepEqual(keys({ kind: 'event', type: 'repair' }), ['repair', 'modification', 'accident', 'other']);
  assert.deepEqual(keys({ kind: 'expense' }), ['expense']);
});

const expenses = [
  { id: 1, date: '2026-01-01', description: 'Stellplatz', category: 'Parken', amountCents: 500, notes: '' },
  { id: 2, date: '2026-03-01', description: 'Zubehör', category: '', amountCents: 100, notes: 'Matten' },
  { id: 3, date: '2026-02-01', description: 'Wäsche', category: 'Pflege', amountCents: 900, notes: '' },
];
const events = [{ id: 1, title: 'Kratzer', type: 'accident', date: '2026-01-15', mileageKm: 5, description: '', notes: '', costCents: null }];

test('eine Liste: Filter, Sortierung, Summe, Kategorien', () => {
  const list = mergeEntries(events, expenses);
  const ids = l => l.map(e => e.kind[1] + e.id);
  assert.deepEqual(categories(expenses), ['Parken', 'Pflege']);
  assert.deepEqual(groups(list), ['Ausgabe', 'Parken', 'Pflege', 'Unfall / Schaden']);
  assert.deepEqual(ids(filterEntries(list, 'matten', null)), ['x2']);
  assert.deepEqual(ids(filterEntries(list, 'schaden', null)), ['v1']);
  assert.deepEqual(ids(filterEntries(list, '', 'Pflege')), ['x3']);
  assert.deepEqual(ids(sortEntries(list, 'date', -1)), ['x2', 'x3', 'v1', 'x1']);
  assert.deepEqual(ids(sortEntries(list, 'amount', 1)), ['v1', 'x2', 'x1', 'x3']);
  assert.equal(sumCents(list), 1500);
  assert.equal(list[0].item.kind, 'event');
});

test('hasYearData', () => {
  assert.equal(hasYearData([{ totalCents: 0, liters: 0, distanceKm: null }]), false);
  assert.equal(hasYearData([{ totalCents: 1, liters: 0, distanceKm: null }]), true);
});

test('validFilter: verschwundene Auswahl fällt auf Alle zurück', () => {
  const options = [['Parken', 'Parken'], ['', 'Ohne Kategorie']];
  assert.equal(validFilter('v:Parken', options), 'v:Parken');
  assert.equal(validFilter('v:', options), 'v:');
  assert.equal(validFilter('v:Maut', options), 'all');
  assert.equal(validFilter('all', []), 'all');
});
