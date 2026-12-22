import { test } from 'node:test';
import assert from 'node:assert/strict';
import { fitSize, carImageUrl, saveNewCar } from './image.js';

test('fitSize verkleinert mit Seitenverhältnis und vergrößert nie', () => {
  assert.deepEqual(fitSize(4000, 3000), { width: 1600, height: 1200 });
  assert.deepEqual(fitSize(3000, 4000), { width: 900, height: 1200 });
  assert.deepEqual(fitSize(4000, 1000), { width: 1600, height: 400 });
  assert.deepEqual(fitSize(640, 480), { width: 640, height: 480 });
  assert.deepEqual(fitSize(10000, 1), { width: 1600, height: 1 });
});

test('carImageUrl enthält die Bild-ID', () => {
  assert.equal(carImageUrl({ id: 3, imageId: 7 }), '/api/cars/3/image?v=7');
  assert.equal(carImageUrl({ id: 3, imageId: null }), null);
  assert.equal(carImageUrl(null), null);
});

function fakeApi(failUploads = 0) {
  const calls = [];
  return {
    calls,
    post: async url => (calls.push(`POST ${url}`), { id: 5 }),
    put: async url => (calls.push(`PUT ${url}`), {}),
    upload: async url => {
      calls.push(`UPLOAD ${url}`);
      if (failUploads-- > 0) throw new Error('Server nicht erreichbar.');
    },
  };
}

test('saveNewCar legt an und lädt danach das Bild hoch', async () => {
  const api = fakeApi();
  assert.equal(await saveNewCar(api, { input: {}, image: 'blob' }), 5);
  assert.deepEqual(api.calls, ['POST /api/cars', 'UPLOAD /api/cars/5/image']);
});

test('saveNewCar legt nach fehlgeschlagenem Upload nicht doppelt an', async () => {
  const api = fakeApi(1);
  const err = await saveNewCar(api, { input: {}, image: 'blob' }).catch(e => e);
  assert.equal(err.carId, 5);
  assert.match(err.message, /Bild nicht hochgeladen: Server nicht erreichbar\./);
  await saveNewCar(api, { id: err.carId, input: {}, image: 'blob' });
  assert.deepEqual(api.calls.slice(2), ['PUT /api/cars/5', 'UPLOAD /api/cars/5/image']);
  assert.equal(api.calls.filter(c => c.startsWith('POST')).length, 1);
});
