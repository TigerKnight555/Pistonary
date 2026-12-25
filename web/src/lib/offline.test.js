import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cacheable, carFromList, createOrQueue, createQueue, goneCarKeys, standText } from './offline.js';
import { createLogout } from './logout.js';
import { label, push, undoTop } from './undo.js';
import { validateReminder, feedUrl } from './reminders.js';

test('nur Dashboard- und Tankdaten werden gespeichert', () => {
  for (const url of ['/api/auth/me', '/api/cars', '/api/cars/3', '/api/cars/3/refuelings', '/api/cars/3/costs?months=1', '/api/cars/3/fuel/stats?view=cons&range=year']) {
    assert.ok(cacheable(url), url);
  }
  for (const url of ['/api/export', '/api/reminders', '/api/calendar', '/api/system/users', '/api/cars/3/vin', '/api/auth/config']) {
    assert.ok(!cacheable(url), url);
  }
});

test('ein Fahrzeug aus der gespeicherten Liste', () => {
  assert.equal(carFromList('/api/cars/2', [{ id: 1 }, { id: 2 }]).id, 2);
  assert.equal(carFromList('/api/cars/9', [{ id: 1 }]), null);
  assert.equal(carFromList('/api/cars/2/todos', [{ id: 2 }]), null);
});

test('Stand in deutscher Schreibweise', () => {
  assert.equal(standText(new Date(2026, 0, 5, 7, 3).getTime()), 'Stand vom 05.01.2026, 07:03 Uhr');
});

// Nachgebaute Teile: ein gemeinsamer Speicher und eine Sperre für beide Tabs.
function fakeStore() {
  const map = new Map();
  return {
    map,
    get: async key => structuredClone(map.get(key)),
    all: async () => structuredClone([...map.values()]),
    change: async (key, fn) => {
      const next = fn(structuredClone(map.get(key)));
      if (next === null) map.delete(key);
      else if (next !== undefined) map.set(key, structuredClone(next));
    },
  };
}
function fakeLock() {
  let tail = Promise.resolve();
  return fn => {
    const result = tail.then(fn);
    tail = result.catch(() => {});
    return result;
  };
}
const fail = status => { throw Object.assign(new Error('nein'), { status }); };

// server merkt sich Tankungen je Schlüssel wie das Backend.
function world() {
  const w = { store: fakeStore(), lock: fakeLock(), user: 1, saved: new Map(), calls: [], answers: {}, cars: { 7: 'alt' }, during: null };
  w.send = async e => {
    w.calls.push(e.serverId ? `PUT ${e.key}` : `POST ${e.key}`);
    await w.during?.(e);
    const status = w.answers[e.key];
    if (status === 'lost') { w.saved.set(e.key, e.input); fail(0); }
    if (status === 'html') return null;
    if (status != null) fail(status);
    if (!e.serverId && w.saved.has(e.key) && w.saved.get(e.key) !== e.input) fail(409);
    w.saved.set(e.key, e.input);
    return { id: 100 };
  };
  w.tab = () => createQueue({
    store: w.store, lock: w.lock, send: w.send,
    me: async () => ({ id: w.user }),
    car: async id => (w.cars[id] ? { createdAt: w.cars[id] } : fail(404)),
  });
  return w;
}
const entry = (key, extra) => ({ key, carId: 7, carCreatedAt: 'alt', input: `${key}-1`, ...extra });

async function filled(...keys) {
  const w = world(), tab = w.tab();
  let at = 0;
  for (const key of keys) await tab.add(entry(key, { at: ++at }), 1);
  return { w, tab };
}

test('sendet der Reihe nach und räumt auf', async () => {
  const { w, tab } = await filled('a', 'b');
  assert.equal(await tab.flush(1), 2);
  assert.deepEqual(w.calls, ['POST a', 'POST b']);
  assert.equal(w.store.map.size, 0);
});

test('zwei Tabs: nichts doppelt, Verworfenes kommt nicht wieder', async () => {
  const { w, tab } = await filled('a', 'b', 'c');
  const other = w.tab();
  w.during = async e => { if (e.key === 'a') await other.remove('b'); };
  await Promise.all([tab.flush(1), other.flush(1)]);
  assert.deepEqual(w.calls, ['POST a', 'POST c']);
  assert.equal(w.store.map.size, 0);
  // Während des Sendens verworfen und abgelehnt: kein Wiedergänger.
  await tab.add(entry('d'), 1);
  w.answers.d = 400;
  w.during = () => other.remove('d');
  await tab.flush(1);
  assert.equal(w.store.map.size, 0);
});

test('Korrektur während des Sendens geht nicht verloren', async () => {
  const { w, tab } = await filled('a');
  w.during = async () => { w.during = null; await w.tab().update('a', 'a-2'); };
  await tab.flush(1);
  assert.equal(w.store.map.get('a').input, 'a-2');
  await tab.flush(1);
  assert.deepEqual(w.calls, ['POST a', 'PUT a']);
  assert.equal(w.saved.get('a'), 'a-2');
  assert.equal(w.store.map.size, 0);
  await assert.rejects(tab.update('a', 'a-3'), /inzwischen/);
});

test('eine alte Ablehnung trifft die neue Fassung nicht', async () => {
  const { w, tab } = await filled('a');
  w.answers.a = 400;
  w.during = async () => { w.during = null; await w.tab().update('a', 'a-2'); };
  await tab.flush(1);
  assert.equal(w.store.map.get('a').error, '');
});

test('verlorene Antwort: Wiederholung mit demselben Schlüssel', async () => {
  const { w, tab } = await filled('a');
  w.answers.a = 'lost';
  assert.equal(await tab.flush(1), 0);
  delete w.answers.a;
  assert.equal(await tab.flush(1), 1);
  assert.equal(w.saved.size, 1);
});

test('Netzfehler, 401 und Antwort ohne ID halten an, ohne etwas zu verwerfen', async () => {
  for (const status of [0, 401, 403, 429, 503, 'html']) {
    const { w, tab } = await filled('a', 'b', 'c');
    w.answers.b = status;
    await tab.flush(1);
    assert.deepEqual(w.calls, ['POST a', 'POST b'], String(status));
    assert.deepEqual([...w.store.map.values()].map(e => [e.key, e.error]), [['b', ''], ['c', '']]);
  }
});

test('abgelehnte Einträge bekommen die Meldung, die übrigen gehen weiter', async () => {
  const { w, tab } = await filled('a', 'b');
  w.answers.a = 400;
  await tab.flush(1);
  assert.equal(w.store.map.get('a').error, 'nein');
  assert.equal(w.store.map.size, 1);
  await tab.flush(1);
  assert.deepEqual(w.calls, ['POST a', 'POST b']);
});

test('Benutzerwechsel: nur der eigene Benutzer sendet', async () => {
  const { w, tab } = await filled('a', 'b');
  await tab.flush(2);
  w.user = 2; // anderes Cookie aus einem zweiten Tab
  await tab.flush(1);
  assert.deepEqual(w.calls, []);
  w.user = 1;
  w.during = () => { w.user = 2; };
  await tab.flush(1);
  assert.deepEqual(w.calls, ['POST a']);
  w.during = null;
  w.user = 1;
  await tab.flush(1);
  assert.equal(w.store.map.size, 0);
});

test('wiederverwendete Fahrzeug-ID: nicht an das neue Fahrzeug', async () => {
  const { w, tab } = await filled('a');
  w.cars[7] = 'neu';
  await tab.flush(1);
  assert.deepEqual(w.calls, []);
  assert.match(w.store.map.get('a').error, /Fahrzeug/);
});

test('404: fehlt nur die korrigierte Tankung, sagt die Meldung das', async () => {
  const { w, tab } = await filled('a');
  await w.store.change('a', e => ({ ...e, serverId: 5 }));
  w.answers.a = 404;
  await tab.flush(1);
  assert.match(w.store.map.get('a').error, /Tankung wurde inzwischen gelöscht/);
  await tab.update('a', 'a-2');
  w.during = () => { delete w.cars[7]; };
  await tab.flush(1);
  assert.match(w.store.map.get('a').error, /Fahrzeug ist nicht mehr verfügbar/);
});

test('neue Tankung: ohne Netz, bei 401 und ohne ID in die Warteschlange', async () => {
  const run = async post => {
    let queued = 0;
    const result = await createOrQueue(post, async () => { queued++; });
    return [result, queued];
  };
  assert.deepEqual(await run(async () => ({ id: 1 })), ['sent', 0]);
  assert.deepEqual(await run(async () => null), ['queued', 1]);
  for (const status of [0, 401, 502, 504]) assert.deepEqual(await run(async () => fail(status)), ['queued', 1], String(status));
  await assert.rejects(run(async () => fail(400)), /nein/);
  await assert.rejects(createOrQueue(async () => fail(401), async () => { throw new Error('voll'); }), /nein/);
});

test('Rückgängig: bei Netz- und Serverfehlern bleibt der Schlüssel', async () => {
  for (const status of [0, 500, 502, 503]) {
    const r = await undoTop(['x', 'y'], async () => fail(status));
    assert.deepEqual(r.stack, ['x', 'y'], String(status));
  }
  for (const status of [401, 409]) assert.deepEqual((await undoTop(['x', 'y'], async () => fail(status))).stack, ['x']);
  const posted = [];
  const ok = await undoTop(['x', 'y'], async t => { posted.push(t); });
  assert.deepEqual([ok.stack, ok.message, posted], [['x'], 'Wiederhergestellt.', ['y']]);
});

test('Abmelden ohne Netz wird gemerkt und zuerst nachgeholt', async () => {
  const data = new Map();
  const storage = { get: k => data.get(k) ?? null, set: (k, v) => data.set(k, String(v)) };
  let status = 0;
  const logout = createLogout(storage, async () => { if (status != null) fail(status); });
  assert.equal(await logout.run(), false);
  assert.equal(logout.pending(), true);
  assert.equal(await logout.finish(), false);
  status = null;
  assert.equal(await logout.finish(), true);
  assert.equal(logout.pending(), false);
});

test('Rückgängig-Stapel und Formulare', () => {
  assert.equal(label(1), 'Gelöscht');
  assert.equal(label(3), '3 Einträge gelöscht');
  assert.equal(push(Array(20).fill('x'), 'y').length, 20);
  assert.equal(validateReminder({ webhookUrl: '', time: '08:00' }, { configured: true }), '');
  assert.match(validateReminder({ webhookUrl: ' ', time: '08:00' }, {}), /Webhook/);
  assert.match(validateReminder({ webhookUrl: 'x', time: '' }, {}), /Uhrzeit/);
  assert.equal(validateReminder({ channel: 'email', webhookUrl: '', time: '08:00', resetCode: true }, {}), '');
  assert.match(validateReminder({ channel: 'discord', webhookUrl: '', time: '08:00' }, { configured: true, channel: 'email' }), /Webhook/);
  const on = { webhookUrl: '', time: '08:00', resetCode: true, password: '' };
  assert.match(validateReminder(on, { configured: true, resetCode: false }), /Passwort/);
  assert.equal(validateReminder(on, { configured: true, resetCode: true }), '');
  assert.match(validateReminder({ ...on, webhookUrl: 'neu' }, { configured: true, resetCode: true }), /Passwort/);
  assert.equal(feedUrl('http://nas:8080', 't'), 'http://nas:8080/kalender/t.ics');
});

test('nicht mehr geteilte Fahrzeuge verschwinden aus dem Speicher', () => {
  const keys = ['owner', '/api/auth/me', '/api/cars', '/api/cars/1', '/api/cars/2', '/api/cars/2/costs?months=1', '/api/cars/12/todos'];
  assert.deepEqual(goneCarKeys(keys, [{ id: 1 }, { id: 12 }]), ['/api/cars/2', '/api/cars/2/costs?months=1']);
  assert.ok(cacheable('/api/cars/2/maintenance/types'));
});
