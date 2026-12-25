import { test } from 'node:test';
import assert from 'node:assert/strict';
import { carFacts, emptyForm, toForm, toInput } from './carform.js';
import { kw2ps } from './format.js';

const car = {
  id: 1, ownerId: 2, createdAt: '2026-11-28 10:00:00',
  manufacturer: 'Toyota', model: 'Celica', year: 1991, powerPs: 132, powerUnit: 'PS',
  fuel: 'Benzin', transmission: 'Automatik', engineCcm: null, mileageKm: 12345.678, odoUnit: 'mi',
  role: 'member', ownerName: 'Ada', sharedCount: 1,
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
  for (const k of ['role', 'ownerName', 'sharedCount']) assert.equal(i[k], undefined);
  assert.equal(i.taxCents, 18000);
  assert.equal(i.mileageKm, 12345.678);
  assert.equal(i.powerPs, 132);
});

const kwCar = { ...car, powerPs: 100, powerUnit: 'kW' };

test('toInput ändert powerPs nicht, wenn die angezeigten kW unverändert sind', () => {
  assert.equal(toInput(toForm(kwCar), kwCar).powerPs, 100);
});

test('toInput rechnet geänderte kW um', () => {
  const f = { ...toForm(kwCar), power: 80 };
  assert.equal(toInput(f, kwCar).powerPs, kw2ps(80));
  assert.equal(kw2ps(80), 109);
});

test('toInput behält powerPs, wenn die Einheit auf PS gewechselt wurde und der Wert passt', () => {
  const f = { ...toForm(kwCar), powerUnit: 'PS', power: 100 };
  assert.equal(toInput(f, kwCar).powerPs, 100);
});

test('toInput schickt nur die Input-Felder der API (Whitelist)', () => {
  const extra = { ...car, hasImage: true, role: 'owner' };
  const i = toInput(toForm(extra), extra);
  assert.deepEqual(Object.keys(i).sort(), [
    'engineCcm', 'fuel', 'insuranceCents', 'manufacturer', 'mileageKm', 'model', 'notes', 'odoUnit',
    'plate', 'powerPs', 'powerUnit', 'purchaseDate', 'purchasePriceCents', 'taxCents', 'transmission', 'unrecordedDefault', 'year',
    'vin', 'modelCode', 'engineCode', 'colorCode', 'colorName', 'catalogUrl',
  ].sort());
  assert.deepEqual(Object.keys(toInput(emptyForm(2020))).sort(), Object.keys(i).sort());
});

test('unrecordedDefault: neue Fahrzeuge "purchase", vorhandene bleiben beim Round-Trip erhalten', () => {
  assert.equal(toInput(emptyForm(2020)).unrecordedDefault, 'purchase');
  for (const mode of ['purchase', 'due', 'none']) {
    const c = { ...car, unrecordedDefault: mode };
    assert.equal(toInput(toForm(c), c).unrecordedDefault, mode);
  }
});

test('Steuer und Versicherung: Euro im Formular, Cent in der API', () => {
  const f = { ...emptyForm(2026), tax: 120.55, insurance: null };
  const input = toInput(f);
  assert.equal(input.taxCents, 12055);
  assert.equal(input.insuranceCents, null);
  assert.equal(toForm({ ...input, unrecordedDefault: 'none' }).tax, 120.55);
});

test('toInput schickt die schreibgeschützte imageVersion nicht zurück', () => {
  const withImage = { ...car, imageVersion: '0123456789abcdef' };
  assert.ok(!('imageVersion' in toForm(withImage)));
  assert.ok(!('imageVersion' in toInput(toForm(withImage), withImage)));
});

test('Kaufpreis und FIN-Felder überstehen den Round-Trip, vinData wird nicht zurückgeschickt', () => {
  const c = {
    ...car, purchasePriceCents: 1234567, vin: 'JT2ST87F5M0012345', modelCode: 'ST184', engineCode: '5S',
    colorCode: '3E5', colorName: 'Rot', catalogUrl: 'https://example.org/katalog', vinData: { Make: 'TOYOTA' }, vinFetchedAt: '2026-12-01 10:00:00',
  };
  const i = toInput(toForm(c), c);
  for (const k of ['purchasePriceCents', 'vin', 'modelCode', 'engineCode', 'colorCode', 'colorName', 'catalogUrl']) assert.equal(i[k], c[k], k);
  assert.ok(!('vinData' in i) && !('vinFetchedAt' in i));
});

test('carFacts zeigt nur Ausgefülltes', () => {
  const facts = Object.fromEntries(carFacts(toForm({ ...car, unrecordedDefault: 'none' })));
  assert.equal(facts.Baujahr, '1991');
  assert.equal(facts.Leistung, '132 PS');
  assert.equal(facts['Tacho zeigt'], 'Meilen');
  assert.match(facts['Kfz-Steuer pro Jahr'], /^180,00/);
  assert.ok(!('Hubraum' in facts) && !('Kaufpreis' in facts) && !('Kennzeichen' in facts));
});
