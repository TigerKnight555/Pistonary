import { test } from 'node:test';
import assert from 'node:assert/strict';
import { soonKmInput, createdDate, carCount } from './settings.js';
import { emptyForm } from './carform.js';

test('soonKmInput rundet in die Einheit', () => {
  assert.equal(soonKmInput(1000, 'km'), 1000);
  assert.equal(soonKmInput(1000, 'mi'), 621);
});

test('createdDate und carCount', () => {
  assert.equal(createdDate('2026-12-22 12:00:00'), '22.12.2026');
  assert.equal(createdDate('kaputt'), '–');
  assert.equal(carCount(1), '1 Fahrzeug');
  assert.equal(carCount(0), '0 Fahrzeuge');
});

test('neue Fahrzeuge bekommen die bevorzugte Einheit', () => {
  assert.equal(emptyForm(2026, 'mi').odoUnit, 'mi');
  assert.equal(emptyForm(2026).odoUnit, 'km');
});
