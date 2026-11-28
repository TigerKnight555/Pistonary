import { test, afterEach } from 'node:test';
import assert from 'node:assert/strict';
import { api, ApiError, onUnauthorized } from './api.js';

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
