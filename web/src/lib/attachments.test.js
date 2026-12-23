import { test } from 'node:test';
import assert from 'node:assert/strict';
import { saveVisitWithImages, roomFor } from './attachments.js';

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
