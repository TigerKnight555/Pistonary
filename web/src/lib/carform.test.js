import { test } from 'node:test';
import assert from 'node:assert/strict';
import { emptyForm, toForm, toInput } from './carform.js';

const car = {
  id: 1, ownerId: 2, createdAt: '2026-11-28 10:00:00',
  manufacturer: 'Toyota', model: 'Celica', year: 1991, powerPs: 132, powerUnit: 'PS',
  fuel: 'Benzin', transmission: 'Automatik', engineCcm: null, mileageKm: 12345.678, odoUnit: 'mi',
  plate: '', notes: '', taxCents: 18000, insuranceCents: null, purchaseDate: null, purchasePriceCents: null,
};

test('emptyForm hat sinnvolle Vorgaben', () => {
  const f = emptyForm(2026);
  assert.equal(f.year, '2026');
  assert.equal(f.fuel, 'Benzin');
  assert.equal(f.odoUnit, 'km');
});

test('toInput ohne Fahrzeug wandelt Zahlen und kW um', () => {
  const f = { ...emptyForm(2020), manufacturer: ' Toyota ', model: 'Celica', power: '97', powerUnit: 'kW', engineCcm: '1998' };
  const i = toInput(f);
  assert.equal(i.manufacturer, 'Toyota');
  assert.equal(i.year, 2020);
  assert.equal(i.powerPs, 132);
  assert.equal(i.powerUnit, 'kW');
  assert.equal(i.engineCcm, 1998);
  assert.equal(i.mileageKm, null);
  assert.equal(i.purchaseDate, null);
});

test('toForm zeigt Leistung und Tacho in der gewählten Einheit', () => {
  const f = toForm({ ...car, powerUnit: 'kW' });
  assert.equal(f.power, 97);
  assert.equal(f.mileage, 7671.25);
});

test('toInput behält nicht angezeigte Felder und entfernt Metadaten', () => {
  const i = toInput(toForm(car), car);
  assert.equal(i.id, undefined);
  assert.equal(i.ownerId, undefined);
  assert.equal(i.createdAt, undefined);
  assert.equal(i.taxCents, 18000);
  assert.equal(i.mileageKm, 12345.678);
  assert.equal(i.powerPs, 132);
});
