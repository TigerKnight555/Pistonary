import { test } from 'node:test';
import assert from 'node:assert/strict';
import { cacheable, carFromList, flushQueue, standText } from './offline.js';
import { label, push } from './undo.js';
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

async function flush(entries, answers) {
  const sent = [], rejected = [], tried = [];
  const count = await flushQueue(entries, {
    send: async e => {
      tried.push(e.key);
      if (answers[e.key] != null) throw Object.assign(new Error('nein'), { status: answers[e.key] });
    },
    sent: e => sent.push(e.key),
    rejected: (e, message) => rejected.push([e.key, message]),
  });
  return { count, sent, rejected, tried };
}

const entries = [{ key: 'b', at: 2 }, { key: 'a', at: 1 }, { key: 'c', at: 3 }];

test('sendet der Reihe nach', async () => {
  const r = await flush(entries, {});
  assert.deepEqual(r.sent, ['a', 'b', 'c']);
  assert.equal(r.count, 3);
});

test('abgelaufene Sitzung und Netzfehler halten an, ohne etwas zu verwerfen', async () => {
  for (const status of [0, 401, 403, 429, 503]) {
    const r = await flush(entries, { b: status });
    assert.deepEqual([r.sent, r.tried, r.rejected], [['a'], ['a', 'b'], []], String(status));
  }
});

test('abgelehnte Einträge bekommen die Meldung, die übrigen gehen weiter', async () => {
  const r = await flush(entries, { a: 400 });
  assert.deepEqual(r.rejected, [['a', 'nein']]);
  assert.deepEqual(r.sent, ['b', 'c']);
  const again = await flush([{ key: 'x', at: 1, error: 'alt' }], {});
  assert.deepEqual(again.tried, []);
});

test('Rückgängig-Stapel und Formulare', () => {
  assert.equal(label(1), 'Gelöscht');
  assert.equal(label(3), '3 Einträge gelöscht');
  assert.equal(push(Array(20).fill('x'), 'y').length, 20);
  assert.equal(validateReminder({ webhookUrl: '', time: '08:00' }, true), '');
  assert.match(validateReminder({ webhookUrl: ' ', time: '08:00' }, false), /Webhook/);
  assert.match(validateReminder({ webhookUrl: 'x', time: '' }, false), /Uhrzeit/);
  assert.equal(feedUrl('http://nas:8080', 't'), 'http://nas:8080/kalender/t.ics');
});
