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
