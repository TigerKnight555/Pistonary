import { test, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { api, ApiError, onUnauthorized, onUndoable, useReadCache } from './api.js';

const realFetch = globalThis.fetch;
afterEach(() => {
  globalThis.fetch = realFetch;
  onUnauthorized(null);
});

const respond = (status, body) => () =>
  Promise.resolve(new Response(body === undefined ? null : JSON.stringify(body), { status }));

test('Netzwerkfehler wird zu ApiError(0)', async () => {
  globalThis.fetch = () => Promise.reject(new TypeError('failed'));
  await assert.rejects(api.get('/api/cars'), e => e instanceof ApiError && e.status === 0 && e.message === 'Server nicht erreichbar.');
});

test('Fehler ohne JSON-Meldung nutzt "Fehler <Status>"', async () => {
  globalThis.fetch = respond(500);
  await assert.rejects(api.get('/api/cars'), e => e.status === 500 && e.message === 'Fehler 500');
});

test('401 ruft den Handler auf, außer bei /api/auth/me und /api/auth/login', async () => {
  let calls = 0;
  onUnauthorized(() => { calls++; });
  globalThis.fetch = respond(401, { error: 'Nicht angemeldet.' });
  await assert.rejects(api.get('/api/cars'), e => e.status === 401);
  assert.equal(calls, 1);
  await assert.rejects(api.get('/api/auth/me'));
  await assert.rejects(api.post('/api/auth/login', {}));
  assert.equal(calls, 1);
});

test('offline kommt der gespeicherte Stand, live() nie', async () => {
  const saved = new Map();
  useReadCache({ ticket: () => 0, save: (u, d) => saved.set(u, d), load: async u => (saved.has(u) ? { data: saved.get(u) } : null) });
  try {
    globalThis.fetch = respond(200, [1]);
    await api.get('/api/cars');
    globalThis.fetch = () => Promise.reject(new TypeError('failed'));
    assert.deepEqual(await api.get('/api/cars'), [1]);
    await assert.rejects(api.live('/api/cars'), e => e.status === 0);
    await assert.rejects(api.post('/api/cars', {}), e => e.status === 0);
  } finally {
    useReadCache(null);
  }
});

test('ein Rückgängig-Schlüssel wird gemeldet', async () => {
  const tokens = [];
  onUndoable(t => tokens.push(t));
  globalThis.fetch = () => Promise.resolve(new Response(null, { status: 204, headers: { 'X-Undo-Token': 'abc' } }));
  await api.del('/api/todos/1');
  assert.deepEqual(tokens, ['abc']);
  onUndoable(null);
});
