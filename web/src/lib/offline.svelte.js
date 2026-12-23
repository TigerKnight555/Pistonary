// Offline: zuletzt gesehene Daten des angemeldeten Benutzers und neue
// Tankungen, die auf ihre Übertragung warten.
import { api, unreachable, useReadCache } from './api.js';
import { idb } from './idb.js';
import { cacheable, carFromList, flushQueue } from './offline.js';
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

  // entry: { key, carId, car, odoUnit, input }
  async add(entry) {
    await idb.put('queue', entry.key, { ...entry, userId, at: Date.now(), error: '' });
    await reload();
  },
  async update(entry, input) {
    await idb.put('queue', entry.key, { ...$state.snapshot(entry), input, error: '' });
    await reload();
    offline.flush();
  },
  async remove(key) {
    await idb.del('queue', key);
    await reload();
  },
  // Beim Löschen des Kontos.
  async wipe() {
    for (const e of await idb.all('queue')) if (e.userId === userId) await idb.del('queue', e.key);
    queue = [];
    await clearReads();
  },

  async flush() {
    if (sending || userId == null || !queue.length) return;
    sending = true;
    const id = userId;
    try {
      // Das Cookie gehört vielleicht inzwischen jemand anderem (anderer Tab).
      const me = await api.live('/api/auth/me');
      if (me.id !== id) return;
      const count = await flushQueue($state.snapshot(queue), {
        send: e => api.post(`/api/cars/${e.carId}/refuelings`, { ...e.input, key: e.key }),
        sent: e => idb.del('queue', e.key),
        rejected: (e, error) => idb.put('queue', e.key, { ...e, error }),
      });
      await reload();
      if (count) quick.refresh();
    } catch (e) {
      // Noch offline oder abgemeldet: die Einträge bleiben liegen.
      if (!unreachable(e.status) && e.status !== 401) console.warn(e);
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
