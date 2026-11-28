import { test } from 'node:test';
import assert from 'node:assert/strict';
import { waitForVersion } from './update.js';

function fakeClock() {
  let t = 0;
  return { now: () => t, sleep: async ms => { t += ms; } };
}

test('wartet über Neustart-Fehler hinweg auf die neue Version', async () => {
  const answers = ['v2.0.0', new Error('Server nicht erreichbar.'), new Error('x'), 'v2.1.0'];
  const get = async () => {
    const a = answers.shift();
    if (a instanceof Error) throw a;
    return a;
  };
  const v = await waitForVersion(get, 'v2.0.0', { interval: 3000, timeout: 600000, ...fakeClock() });
  assert.equal(v, 'v2.1.0');
});

test('gibt nach dem Timeout mit Hinweis auf das Protokoll auf', async () => {
  await assert.rejects(
    waitForVersion(async () => 'v2.0.0', 'v2.0.0', { interval: 3000, timeout: 9000, ...fakeClock() }),
    /läuft möglicherweise noch.*\/var\/log\/pistonary-selfupdate\.log/,
  );
});
