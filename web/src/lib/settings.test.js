import { test } from 'node:test';
import assert from 'node:assert/strict';
import { soonKmInput, createdDate, carCount, createPatcher } from './settings.js';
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

function harness(send, load) {
  let user = { id: 1, settings: { theme: 'system', soonDays: 30 } };
  const sent = [];
  const patch = createPatcher({
    get: () => user,
    set: u => (user = u),
    send: p => (sent.push(p), send(p)),
    load,
  });
  return { patch, sent, get: () => user, set: u => (user = u) };
}

test('wartende Änderungen gehen nicht unter einem anderen Benutzer raus', async () => {
  const h = harness(async p => ({ ...p }));
  const a = h.patch({ theme: 'dark' });
  const b = h.patch({ soonDays: 5 });
  h.set({ id: 2, settings: { theme: 'light' } });
  await Promise.all([a, b]);
  assert.deepEqual(h.sent, []);
  assert.deepEqual(h.get().settings, { theme: 'light' });
});

test('bei einem Fehler gilt wieder der Stand des Servers', async () => {
  const fail = async () => { throw new Error('kaputt'); };
  const h = harness(fail, async () => ({ id: 1, settings: { theme: 'light', soonDays: 30 } }));
  await assert.rejects(h.patch({ theme: 'dark' }));
  assert.deepEqual(h.get().settings, { theme: 'light', soonDays: 30 });
});

test('ohne Server wird zurückgenommen', async () => {
  const fail = async () => { throw new Error('offline'); };
  const h = harness(fail, fail);
  const a = assert.rejects(h.patch({ theme: 'dark' }));
  const b = assert.rejects(h.patch({ soonDays: 5 }));
  await Promise.all([a, b]);
  assert.deepEqual(h.get().settings, { theme: 'system', soonDays: 30 });
});
