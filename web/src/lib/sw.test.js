import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';

const source = readFileSync(new URL('../sw/sw.js', import.meta.url), 'utf8')
  .replace('__PRECACHE__', JSON.stringify(['/', '/theme.js', '/assets/a.js']));
const strategy = new Function('self', `${source}; return strategy;`)({ addEventListener() {} });
const origin = 'https://pistonary.test';
const of = (path, method = 'GET', mode = 'cors') => strategy(method, mode, origin + path, origin);

test('Daten, Zustand und Kalender werden nie gespeichert', () => {
  for (const path of ['/api/cars', '/api/auth/me', '/api/system/instance', '/healthz', '/kalender/abc.ics']) {
    assert.equal(of(path), null, path);
    assert.equal(of(path, 'GET', 'navigate'), null, path);
  }
});

test('Oberfläche: Seite vom Server, Dateien mit Prüfsumme aus dem Speicher', () => {
  assert.equal(of('/', 'GET', 'navigate'), 'page');
  assert.equal(of('/index.html'), 'page');
  assert.equal(of('/assets/a.js'), 'asset');
  assert.equal(of('/theme.js'), 'file');
  assert.equal(of('/sw.js'), null);
});

test('nur GET vom eigenen Server', () => {
  assert.equal(of('/', 'POST'), null);
  assert.equal(strategy('GET', 'cors', 'https://fremd.test/assets/a.js', origin), null);
});

test('Seite: antwortet nur ein Proxy, kommt die gespeicherte Oberfläche', async () => {
  const run = async (kind, status) => {
    const caches = { open: async () => ({ match: async () => 'gespeichert', put() {} }) };
    const respond = new Function('self', 'caches', 'fetch', `${source}; return respond;`)(
      { addEventListener() {} }, caches, async () => ({ status, ok: status < 300, clone() {} }));
    const res = await respond(kind, {});
    return res === 'gespeichert' ? res : res.status;
  };
  for (const status of [502, 503, 504]) assert.equal(await run('page', status), 'gespeichert');
  assert.equal(await run('page', 200), 200);
  assert.equal(await run('page', 500), 500);
});
