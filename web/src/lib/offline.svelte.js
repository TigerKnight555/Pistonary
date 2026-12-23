// Offline: zuletzt gesehene Daten des angemeldeten Benutzers und neue
// Tankungen, die auf ihre Übertragung warten.
import { api, useReadCache } from './api.js';
import { idb } from './idb.js';
import { cacheable, carFromList, createQueue, goneCarKeys } from './offline.js';
import { quick } from './quick.svelte.js';

let stale = $state(null); // Zeitpunkt des ältesten angezeigten Stands
let queue = $state([]); // wartende Tankungen des Benutzers
let sending = $state(false);
let userId = null;
// Zählt beim Leeren hoch: verspätete Antworten werden nicht mehr gespeichert.
let epoch = 0;

useReadCache({
  ticket: () => epoch,
  async save(url, data, ticket) {
    stale = null;
    if (ticket !== epoch || !cacheable(url)) return;
    await idb.put('reads', url, { data, at: Date.now() }).catch(() => {});
    if (url === '/api/cars') {
      for (const key of goneCarKeys(await idb.keys('reads'), data)) await idb.del('reads', key).catch(() => {});
    }
  },
  async load(url) {
    if (!cacheable(url)) return null;
    let hit = await idb.get('reads', url);
    if (!hit) {
      const list = await idb.get('reads', '/api/cars');
      const car = carFromList(url, list?.data);
      hit = car && { data: car, at: list.at };
    }
    if (hit && (stale == null || hit.at < stale)) stale = hit.at;
    return hit ?? null;
  },
});

const queued = createQueue({
  store: {
    get: key => idb.get('queue', key),
    all: () => idb.all('queue'),
    change: (key, fn) => idb.change('queue', key, fn),
  },
  lock: fn => (navigator.locks ? navigator.locks.request('pistonary-queue', fn) : fn()),
  send: e => (e.serverId
    ? api.put(`/api/refuelings/${e.serverId}`, e.input)
    : api.post(`/api/cars/${e.carId}/refuelings`, { ...e.input, key: e.key })),
  me: () => api.live('/api/auth/me'),
  car: id => api.live(`/api/cars/${id}`),
});

async function reload() {
  const all = await idb.all('queue');
  queue = all.filter(e => e.userId === userId).sort((a, b) => a.at - b.at);
}

async function clearReads() {
  epoch++;
  stale = null;
  await idb.clear('reads');
}

export const offline = {
  get stale() { return stale; },
  get queue() { return queue; },
  get sending() { return sending; },

  // Nach jeder An- oder Abmeldung; ein anderer Benutzer sieht nichts vom alten.
  async setUser(user) {
    const owner = await idb.get('reads', 'owner');
    if (!user || (owner != null && owner !== user.id)) await clearReads();
    userId = user?.id ?? null;
    if (user) {
      await idb.put('reads', 'owner', user.id).catch(() => {});
      // Die Anmeldung kam per POST und liegt noch nicht im Speicher.
      if (stale == null) await idb.put('reads', '/api/auth/me', { data: $state.snapshot(user), at: Date.now() }).catch(() => {});
    }
    await reload();
    if (user) offline.flush();
  },

  // entry: { key, userId, carId, carCreatedAt, car, odoUnit, input }. userId
  // stammt vom Öffnen des Dialogs: nach einem 401 ist niemand mehr angemeldet.
  async add({ userId: owner, ...entry }) {
    // Der Browser soll wartende Tankungen nicht bei Platzmangel wegräumen.
    if (!(await idb.all('queue')).length) navigator.storage?.persist?.().catch(() => {});
    await queued.add(entry, owner);
    await reload();
  },
  async update(entry, input) {
    try {
      await queued.update(entry.key, input);
    } finally {
      await reload();
    }
    offline.flush();
  },
  async remove(key) {
    await queued.remove(key);
    await reload();
  },
  // Beim Löschen des Kontos.
  async wipe() {
    for (const e of await idb.all('queue')) if (e.userId === userId) await idb.del('queue', e.key);
    queue = [];
    await clearReads();
  },

  async flush() {
    if (sending || userId == null) return;
    sending = true;
    try {
      const count = await queued.flush(userId);
      await reload();
      if (count) quick.refresh();
    } catch (e) {
      console.warn(e);
    } finally {
      sending = false;
    }
  },
};

window.addEventListener('online', () => {
  offline.flush();
  quick.refresh();
});
setInterval(() => offline.flush(), 60_000);
