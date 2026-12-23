import { test } from 'node:test';
import assert from 'node:assert/strict';
import { samePart, usedParts, inCatalog, matches, numberFor, shopSuggestions, catalogForm, catalogInput } from './parts.js';

const entry = (o = {}) => ({ id: 1, name: 'Ölfilter', typeId: 7, oemNo: '90915-10001', notes: '', numbers: [{ brand: 'Mann', number: 'W 68/3' }], ...o });
const visit = (date, typeIds, parts) => ({ date, items: typeIds.map(typeId => ({ typeId })), parts });
const part = (name, partNo = '', priceCents = null) => ({ name, partNo, priceCents });

test('samePart: Nummer geht vor Name', () => {
  assert.ok(samePart(part('A', '90915 10001'), part('B', '90915-10001')));
  assert.ok(!samePart(part('A', '1'), part('A', '2')));
  assert.ok(samePart(part('Öl', ''), part('öl ', '5')));
  assert.ok(!samePart(part('', ''), part('', '')));
});

test('usedParts fasst zusammen: neuester Termin zuerst, letzter Preis', () => {
  const u = usedParts([
    visit('2026-05-01', [7], [part('Ölfilter', '90915-10001')]),
    visit('2025-05-01', [8], [part('Oelfilter', '90915 10001', 900)]),
  ]);
  assert.equal(u.length, 1);
  assert.deepEqual([u[0].name, u[0].date, u[0].priceCents, u[0].count, u[0].typeIds], ['Ölfilter', '2026-05-01', 900, 2, [7, 8]]);
});

test('inCatalog, Suche und Nummer zur Bezeichnung', () => {
  assert.ok(inCatalog(entry(), part('Filter', 'w68/3')));
  assert.ok(inCatalog(entry(), part('ölfilter')));
  assert.ok(!inCatalog(entry(), part('Luftfilter', '1')));
  assert.ok(matches('w683', ['W 68/3']));
  assert.ok(!matches('xyz', ['W 68/3', null]));
  assert.equal(numberFor('ölfilter', [entry()], []), '90915-10001');
  assert.equal(numberFor('Dichtring', [entry()], [part('Dichtring', '12')]), '12');
  assert.equal(numberFor('', [entry()], []), '');
});

test('shopSuggestions: fällige Arten aus Katalog und letztem Termin, ohne Gelistetes', () => {
  const status = (id, s, tracked = true) => ({ type: { id, label: `Art ${id}` }, status: s, tracked, interval: { active: true } });
  const args = {
    entries: [status(7, 'overdue'), status(8, 'ok'), status(9, 'soon', false), status(10, 'ok')],
    visits: [
      visit('2026-05-01', [7, 8], [part('Wischer', 'W1')]),
      visit('2025-05-01', [7], [part('Ölfilter', '90915-10001'), part('Dichtring', 'D1'), part('Motoröl')]),
      visit('2025-04-01', [10], [part('Kerze', 'K1')]),
    ],
    catalog: [entry()],
    items: [{ name: 'Öl', partNo: 'd1', done: false }, { name: 'Motoröl', partNo: '', done: true }],
    todos: [{ typeId: 10, until: '2027-01-01' }, { typeId: 8, until: '2028-01-01' }],
    today: '2026-12-23',
  };
  const out = shopSuggestions(args);
  assert.deepEqual(out.map(s => [s.typeId, s.items.map(i => i.name)]), [[7, ['Ölfilter', 'Motoröl']], [10, ['Kerze']]]);
});

test('Katalogformular: unverändert speichern ändert nichts', () => {
  const e = entry({ numbers: [{ brand: '', number: 'AB 12' }] });
  const { id, ...input } = e;
  assert.deepEqual(catalogInput(catalogForm(e)), input);
  assert.equal(catalogInput(catalogForm(null, { name: ' X ' })).typeId, null);
});
