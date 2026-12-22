import { test } from 'node:test';
import assert from 'node:assert/strict';
import {
  eventForm, toEventInput, expenseForm, toExpenseInput, validateEvent, validateExpense,
  categories, filterEvents, filterExpenses, sortEntries, sumCents, hasYearData, validFilter } from './costs.js';

test('unverändertes Speichern lässt Meilen und Cent unverändert', () => {
  const e = {
    title: 'Unfall', type: 'accident', date: '2026-01-02', mileageKm: 12345.678, costCents: 1999,
    description: 'd', notes: 'n',
  };
  assert.deepEqual(toEventInput(eventForm(e, 'mi', ''), 'mi', e.mileageKm), e);
  const empty = { ...e, mileageKm: null, costCents: null };
  assert.deepEqual(toEventInput(eventForm(empty, 'km', ''), 'km', null), empty);
  const x = { date: '2026-01-02', description: 'Parken', category: '', amountCents: 57, notes: '' };
  assert.deepEqual(toExpenseInput(expenseForm(x, '')), x);
});

test('neue Formulare und Prüfung', () => {
  assert.equal(eventForm(null, 'km', '2026-12-22').date, '2026-12-22');
  assert.equal(validateEvent(toEventInput(eventForm(null, 'km', '2026-12-22'), 'km')), 'Bitte einen Titel angeben.');
  const x = toExpenseInput({ ...expenseForm(null, '2026-12-22'), description: 'a' });
  assert.equal(validateExpense(x), 'Bitte einen Betrag angeben.');
  assert.equal(validateExpense({ ...x, amountCents: 0 }), '');
});

const expenses = [
  { id: 1, date: '2026-01-01', description: 'Stellplatz', category: 'Parken', amountCents: 500, notes: '' },
  { id: 2, date: '2026-03-01', description: 'Zubehör', category: '', amountCents: 100, notes: 'Matten' },
  { id: 3, date: '2026-02-01', description: 'Wäsche', category: 'Pflege', amountCents: 900, notes: '' },
];

test('Filter, Sortierung, Summe, Kategorien', () => {
  assert.deepEqual(categories(expenses), ['Parken', 'Pflege']);
  assert.deepEqual(filterExpenses(expenses, 'matten', null).map(e => e.id), [2]);
  assert.deepEqual(filterExpenses(expenses, '', '').map(e => e.id), [2]);
  assert.deepEqual(filterExpenses(expenses, '', 'Pflege').map(e => e.id), [3]);
  assert.deepEqual(sortEntries(expenses, 'date', -1).map(e => e.id), [2, 3, 1]);
  assert.deepEqual(sortEntries(expenses, 'amount', 1).map(e => e.id), [2, 1, 3]);
  assert.equal(sumCents(expenses), 1500);
  const events = [{ title: 'Kratzer', type: 'accident', date: '2026-01-01', description: '', notes: '', costCents: null }];
  assert.equal(filterEvents(events, 'schaden', '').length, 1);
  assert.equal(filterEvents(events, '', 'repair').length, 0);
  assert.equal(sumCents(events), 0);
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
