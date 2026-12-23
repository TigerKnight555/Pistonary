import { test } from 'node:test';
import assert from 'node:assert/strict';
import { vinInfo, vinRows, vinApplyPlan, vinDiffs, hpToPs } from './vin.js';

test('FIN: Länge und verbotene Zeichen', () => {
  assert.equal(vinInfo('ABC').ok, false);
  assert.equal(vinInfo('JT2ST87F5M001234O').ok, false);
});

test('FIN: Prüfziffer, Region und Modelljahr als Hinweise', () => {
  const us = vinInfo('1m8gdm9axkp042788', 1990, 2026);
  assert.equal(us.check, true);
  assert.equal(us.northAmerica, true);
  assert.equal(us.year, 1989);
  const eu = vinInfo('WVWZZZ1JZ3W386752', 2003, 2026);
  assert.equal(eu.northAmerica, false);
  assert.equal(eu.region, 'Europa');
  assert.equal(eu.maker, 'Volkswagen');
  assert.equal(eu.year, 2003);
});

const data = {
  Make: 'TOYOTA', ModelYear: '1991', EngineHP: '135', DisplacementCC: '2200.00', FuelTypePrimary: 'Gasoline', EngineModel: '5s',
};

test('hp werden in PS umgerechnet', () => {
  assert.equal(hpToPs(135), 137);
  assert.ok(vinRows(data).some(([k, v]) => k === 'Leistung' && v.includes('137 PS')));
});

test('Übernehmen füllt nur leere Felder', () => {
  const car = { year: 1990, engineCcm: null, powerPs: null, fuel: '', transmission: 'Manuell', engineCode: '' };
  assert.deepEqual(vinApplyPlan(car, data).map(x => [x.key, x.value]),
    [['engineCcm', 2200], ['powerPs', 137], ['fuel', 'Benzin'], ['engineCode', '5S']]);
  assert.deepEqual(vinApplyPlan(car, null), []);
  assert.deepEqual(vinApplyPlan(car, { EngineHP: 'x', ModelYear: '0' }), []);
});

test('Abweichungen werden nur gemeldet', () => {
  assert.equal(vinDiffs({ year: 1990, powerPs: 100, engineCode: '3S' }, data).length, 3);
});
