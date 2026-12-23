import { test } from 'node:test';
import assert from 'node:assert/strict';
import { backupWarning, confirmRestore, fileSize } from './backup.js';

const now = Date.parse('2026-06-10T12:00:00Z');

test('backupWarning', () => {
  const ok = { enabled: true, lastError: '', lastSuccess: '2026-06-08T00:30:00Z' };
  assert.equal(backupWarning(null, now), '');
  assert.equal(backupWarning(ok, now), '');
  assert.match(backupWarning({ ...ok, lastSuccess: '2026-06-07T00:30:00Z' }, now), /älter als 3 Tage/);
  assert.match(backupWarning({ ...ok, lastError: 'x' }, now), /fehlgeschlagen/);
  assert.match(backupWarning({ ...ok, lastSuccess: null }, now), /noch keine/);
  assert.equal(backupWarning({ ...ok, enabled: false, lastError: 'x' }, now), '');
  // falsch gehende Uhr
  assert.match(backupWarning({ ...ok, lastSuccess: '2030-01-01T00:00:00Z' }, now), /noch keine/);
  assert.equal(backupWarning({ ...ok, lastSuccess: '2026-06-10T12:01:00Z' }, now), '');
  assert.match(backupWarning({ ...ok, secondError: 'x' }, now), /zweite Ziel/);
  assert.match(backupWarning({ ...ok, lastWarning: 'x' }, now), /Warnung/);
});

test('confirmRestore: nur 4xx heißt „nicht begonnen“', async () => {
  const fail = status => async () => { throw Object.assign(new Error('x'), { status }); };
  assert.equal(await confirmRestore(async () => null), true);
  for (const status of [0, 500, 502, 503, 504]) assert.equal(await confirmRestore(fail(status)), false);
  for (const status of [400, 401, 409]) await assert.rejects(confirmRestore(fail(status)), /x/);
});

test('fileSize', () => {
  assert.equal(fileSize(10), '1 KB');
  assert.equal(fileSize(1.5 * 1024 ** 2), '1,5 MB');
  assert.equal(fileSize(2 * 1024 ** 3), '2,00 GB');
});
