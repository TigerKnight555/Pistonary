import { test } from 'node:test';
import assert from 'node:assert/strict';
import { backupWarning, fileSize } from './backup.js';

const now = Date.parse('2026-06-10T12:00:00Z');

test('backupWarning', () => {
  const ok = { enabled: true, lastError: '', lastSuccess: '2026-06-08T00:30:00Z' };
  assert.equal(backupWarning(null, now), '');
  assert.equal(backupWarning(ok, now), '');
  assert.match(backupWarning({ ...ok, lastSuccess: '2026-06-07T00:30:00Z' }, now), /älter als 3 Tage/);
  assert.match(backupWarning({ ...ok, lastError: 'x' }, now), /fehlgeschlagen/);
  assert.match(backupWarning({ ...ok, lastSuccess: null }, now), /noch keine/);
  assert.equal(backupWarning({ ...ok, enabled: false, lastError: 'x' }, now), '');
});

test('fileSize', () => {
  assert.equal(fileSize(10), '1 KB');
  assert.equal(fileSize(1.5 * 1024 ** 2), '1,5 MB');
  assert.equal(fileSize(2 * 1024 ** 3), '2,00 GB');
});
