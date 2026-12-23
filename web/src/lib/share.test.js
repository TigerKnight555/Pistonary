import { test } from 'node:test';
import assert from 'node:assert/strict';
import { isMember, shareLabel, deleteCarText, accountShareText, userShareText, leaveText, people } from './share.js';

const car = { manufacturer: 'VW', model: 'Golf' };

test('Kennzeichnung', () => {
  assert.equal(shareLabel({ ...car, role: 'member', ownerName: 'Ada' }), 'geteilt von Ada');
  assert.equal(shareLabel({ ...car, role: 'owner', sharedCount: 2 }), 'geteilt mit 2');
  assert.equal(shareLabel({ ...car, role: 'owner', sharedCount: 0 }), '');
  assert.equal(shareLabel(null), '');
  // Ein alter gespeicherter Stand ohne Rolle gilt als eigenes Fahrzeug.
  assert.equal(isMember(car), false);
});

test('Rückfragen nennen die Zahl der Betroffenen', () => {
  assert.equal(people(1), '1 Person');
  assert.match(deleteCarText({ ...car, sharedCount: 3 }), /VW Golf.*mit 3 Personen geteilt.*LÖSCHEN/);
  assert.doesNotMatch(deleteCarText({ ...car, sharedCount: 0 }), /geteilt/);
  assert.match(accountShareText(1), /mit 1 Person geteilt/);
  assert.equal(accountShareText(0), '');
  assert.match(userShareText('Ada', 2), /von Ada sind mit 2 Personen/);
  assert.match(leaveText({ ...car, ownerName: 'Ada' }), /Nur Ada/);
});
