import { test } from 'node:test';
import assert from 'node:assert/strict';
import { saveVisitWithImages, roomFor, newKey } from './attachments.js';

test('nach einem gescheiterten Bild wird der Termin nicht noch einmal angelegt', async () => {
  const calls = [];
  let fail = true;
  const api = {
    post: async (url, body) => (calls.push(['post', url, body.todoId]), { id: 5 }),
    put: async url => calls.push(['put', url]),
    del: async url => {
      calls.push(['del', url]);
      throw Object.assign(new Error('weg'), { status: 404 });
    },
    uploadNew: async (url, blob) => {
      calls.push(['upload', blob]);
      if (blob === 'b' && fail) throw new Error('Netz.');
      return { id: 1, version: 'v' };
    },
  };
  const state = { savedId: null, removed: [3], pending: [{ kind: 'photo', blob: 'a' }, { kind: 'invoice', blob: 'b' }] };
  const opts = { carId: 2, input: {}, todoId: 9 };
  await assert.rejects(saveVisitWithImages(api, state, opts), /Der Termin ist gespeichert.*Netz\./);
  assert.deepEqual([state.savedId, state.removed, state.pending.map(p => p.blob)], [5, [], ['b']]);
  fail = false;
  calls.length = 0;
  await saveVisitWithImages(api, state, opts);
  assert.deepEqual(calls, [['put', '/api/visits/5'], ['upload', 'b']]);
  assert.equal(state.pending.length, 0);
});

test('roomFor', () => {
  assert.equal(roomFor(8, 5, 10), 2);
  assert.equal(roomFor(10, 1, 10), 0);
});

test('newKey liefert zufällige UUIDs', () => {
  assert.match(newKey(), /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
  assert.notEqual(newKey(), newKey());
});

test('verlorene Antwort: derselbe Schlüssel, geänderte Eingaben werden nachgespeichert', async () => {
  const calls = [];
  let lose = 1;
  let loseImage = 1;
  const api = {
    post: async (url, body) => {
      calls.push(['post', body.key]);
      if (lose-- > 0) throw new Error('Netz.');
      return { id: 5 };
    },
    put: async url => calls.push(['put', url]),
    uploadNew: async url => {
      calls.push(['upload', url]);
      if (loseImage-- > 0) throw new Error('Netz.');
      return { id: 1, version: 'v' };
    },
  };
  const state = { savedId: null, removed: [], pending: [{ kind: 'photo', blob: 'a' }] };
  const opts = { carId: 2, input: {} };
  await assert.rejects(saveVisitWithImages(api, state, opts), /Netz/);
  await assert.rejects(saveVisitWithImages(api, state, opts), /Netz/);
  await saveVisitWithImages(api, state, opts);
  const key = calls[0][1];
  assert.ok(key);
  const upload = calls[3][1];
  assert.match(upload, /^\/api\/visits\/5\/attachments\?kind=photo&key=[0-9a-f-]{36}$/);
  assert.deepEqual(calls, [['post', key], ['post', key], ['put', '/api/visits/5'], ['upload', upload], ['put', '/api/visits/5'], ['upload', upload]]);
});
