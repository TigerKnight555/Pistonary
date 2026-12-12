import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseCsv, deDate, parseNum, parseRefuelings } from './csv.js';

test('deDate: deutsche und ISO-Daten', () => {
  assert.equal(deDate('10.01.2026'), '2026-01-10');
  assert.equal(deDate('5.3.26'), '2026-03-05');
  assert.equal(deDate('2026-01-10'), '2026-01-10');
  assert.equal(deDate('31.02.2026'), null);
  assert.equal(deDate('quatsch'), null);
});

test('parseNum: deutsch und englisch', () => {
  assert.equal(parseNum('1.234,56', true), 1234.56);
  assert.equal(parseNum('43,5 €', true), 43.5);
  assert.equal(parseNum('43.5', false), 43.5);
  assert.equal(parseNum('105.000', false, true), 105000);
  assert.equal(parseNum('abc', true), null);
  assert.equal(parseNum('', true), null);
});

test('parseCsv: BOM, Anführungszeichen, Trenner', () => {
  const rows = parseCsv('﻿a;b\r\n"x; y";2\r\n');
  assert.deepEqual(rows, [['a', 'b'], ['x; y', '2']]);
  assert.deepEqual(parseCsv('a,b\n1,2'), [['a', 'b'], ['1', '2']]);
});

test('Export des Backends lässt sich wieder einlesen', () => {
  const csv = '﻿Datum;Liter;Preis;Kilometerstand;Teiltankung;Sorte;Tankstelle;Notiz\r\n' +
    '10.01.2026;30,00;43,50;1500;nein;Super E10;Jet;"mit; Semikolon"\r\n' +
    '20.01.2026;12,5;20,00;1800;ja;;Aral;\r\n';
  const r = parseRefuelings(csv);
  assert.equal(r.error, undefined);
  assert.deepEqual(r.errors, []);
  assert.equal(r.items.length, 2);
  assert.deepEqual(r.items[0], {
    date: '2026-01-10', liters: 30, priceCents: 4350, mileageKm: 1500, partial: false, missed: false,
    grade: 'Super E10', station: 'Jet', notes: 'mit; Semikolon',
  });
  assert.equal(r.items[1].partial, true);
  assert.equal(r.items[1].liters, 12.5);
});

test('Kommatrenner, englische Zahlen, ISO-Datum, Preis pro Liter', () => {
  const csv = 'date,odometer,liters,price per liter\n2026-02-01,"105.000",40.5,1.50\n';
  const r = parseRefuelings(csv);
  assert.deepEqual(r.errors, []);
  assert.equal(r.items[0].mileageKm, 105000);
  assert.equal(r.items[0].priceCents, 6075);
});

test('Meilen werden in km umgerechnet', () => {
  const r = parseRefuelings('Datum;Kilometerstand;Liter;Preis\n01.02.2026;1000;10;15\n', 'mi');
  assert.equal(r.items[0].mileageKm, 1609.3);
});

test('Ungültige Zeile wird mit Zeilennummer gemeldet', () => {
  const r = parseRefuelings('Datum;Kilometerstand;Liter;Preis\n01.02.2026;1000;10;15\nkaputt;5;5;5\n03.02.2026;1100;0;9\n');
  assert.equal(r.items.length, 1);
  assert.equal(r.total, 3);
  assert.match(r.errors[0], /^Zeile 2: /);
  assert.match(r.errors[1], /^Zeile 3: /);
});

test('Unbekannte Spalten ergeben einen Fehler', () => {
  const r = parseRefuelings('foo;bar\n1;2\n');
  assert.match(r.error, /Spalten/);
});
