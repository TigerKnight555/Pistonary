// Kleiner Schlüssel-Wert-Speicher auf IndexedDB. Ohne IndexedDB (z. B. privates
// Fenster) liefert Lesen nichts; Schreiben schlägt dann fehl.
const STORES = ['reads', 'queue'];
let opening = null;

function open() {
  opening ??= new Promise((resolve, reject) => {
    const req = indexedDB.open('pistonary', 1);
    req.onupgradeneeded = () => STORES.forEach(s => req.result.createObjectStore(s));
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  }).catch(e => {
    opening = null;
    throw e;
  });
  return opening;
}

async function run(store, mode, work) {
  const db = await open();
  return new Promise((resolve, reject) => {
    const tx = db.transaction(store, mode);
    const req = work(tx.objectStore(store));
    tx.oncomplete = () => resolve(req?.result);
    tx.onerror = tx.onabort = () => reject(tx.error);
  });
}

const quiet = promise => promise.catch(() => undefined);

export const idb = {
  get: (store, key) => quiet(run(store, 'readonly', s => s.get(key))),
  all: store => quiet(run(store, 'readonly', s => s.getAll())).then(v => v ?? []),
  keys: store => quiet(run(store, 'readonly', s => s.getAllKeys())).then(v => v ?? []),
  put: (store, key, value) => run(store, 'readwrite', s => s.put(value, key)),
  // Lesen und Schreiben in einer Transaktion: null löscht, undefined lässt stehen.
  change: (store, key, fn) => run(store, 'readwrite', s => {
    const req = s.get(key);
    req.onsuccess = () => {
      const next = fn(req.result);
      if (next === null) s.delete(key);
      else if (next !== undefined) s.put(next, key);
    };
    return req;
  }),
  del: (store, key) => run(store, 'readwrite', s => s.delete(key)),
  clear: store => quiet(run(store, 'readwrite', s => s.clear())),
};
