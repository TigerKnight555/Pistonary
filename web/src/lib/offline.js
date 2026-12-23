// Reine Logik für offline: was zwischengespeichert wird und wie wartende
// Tankungen übertragen werden.
import { unreachable } from './api.js';

// Nur Dashboard und Tankbuch; nie Konto-, System- oder Geheimdaten.
const CACHEABLE = /^\/api\/(auth\/me|cars|maintenance\/types|cars\/\d+(\/(maintenance\/types|maintenance|todos|costs|refuelings|tires|shopping|catalog|fuel\/stats))?)(\?.*)?$/;

export const cacheable = url => CACHEABLE.test(url);

export function standText(at) {
  const d = new Date(at);
  const two = n => String(n).padStart(2, '0');
  return `Stand vom ${two(d.getDate())}.${two(d.getMonth() + 1)}.${d.getFullYear()}, ${two(d.getHours())}:${two(d.getMinutes())} Uhr`;
}

// Fehlt ein einzelnes Fahrzeug im Speicher, reicht der Eintrag aus der Liste.
export function carFromList(url, list) {
  const id = Number(url.match(/^\/api\/cars\/(\d+)$/)?.[1]);
  return (id && list?.find(c => c.id === id)) || null;
}

// Gespeicherte Stände von Fahrzeugen, die nicht mehr in der frischen Liste
// stehen (gelöscht oder nicht mehr geteilt).
export function goneCarKeys(keys, cars) {
  const ids = new Set(cars.map(c => c.id));
  return keys.filter(k => {
    const id = k.match(/^\/api\/cars\/(\d+)([/?]|$)/)?.[1];
    return id != null && !ids.has(Number(id));
  });
}

const CAR_GONE = 'Das Fahrzeug ist nicht mehr verfügbar (gelöscht oder nicht mehr mit dir geteilt).';
const REF_GONE = 'Diese Tankung wurde inzwischen gelöscht, die Korrektur lässt sich nicht übertragen. Bitte im Tankbuch prüfen und den Eintrag hier verwerfen.';

// Fehler, bei denen die Übertragung anhält und später erneut versucht.
const pause = status => status === 0 || status === 401 || status === 403 || status === 429 || status >= 500;

// Neue Tankung aus dem Dialog: ohne Netz, bei abgelaufener Sitzung oder ohne
// Antwort mit ID (Anmeldeseite eines Proxys) kommt sie in die Warteschlange.
export async function createOrQueue(post, queue) {
  let cause = new Error('Keine gültige Antwort vom Server.');
  try {
    if ((await post())?.id) return 'sent';
  } catch (e) {
    if (!unreachable(e.status) && e.status !== 401) throw e;
    cause = e;
  }
  try {
    await queue();
  } catch {
    throw cause; // ohne Speicher bleibt die Eingabe im Dialog
  }
  return 'queued';
}

// Warteschlange auf einem gemeinsamen Speicher aller Tabs.
//   store: get(key), all(), change(key, fn) — lesen und schreiben in einer
//          Transaktion; fn liefert null (löschen), undefined (lassen) oder neu.
//   lock:  führt fn aus, während kein anderer Tab überträgt.
// Jede Korrektur zählt rev hoch: eine Antwort gilt nur der gesendeten Fassung.
export function createQueue({ store, lock, send, me, car }) {
  // Nur ändern, was noch da und unverändert ist; Verworfenes bleibt weg.
  const unchanged = (sent, fn) => store.change(sent.key, now => (now && now.rev === sent.rev ? fn(now) : undefined));
  const reject = (entry, error) => unchanged(entry, now => ({ ...now, error }));

  // Liefert false, wenn die Übertragung anhalten muss.
  async function transfer(entry, userId) {
    let res;
    try {
      // Das Cookie gehört vielleicht inzwischen jemand anderem (anderer Tab).
      if ((await me())?.id !== userId) return false;
      if (entry.carCreatedAt) {
        const created = (await car(entry.carId))?.createdAt;
        if (!created) return false;
        // Gelöschte IDs werden neu vergeben: nicht an ein anderes Fahrzeug.
        if (created !== entry.carCreatedAt) {
          await reject(entry, 'Das Fahrzeug gibt es nicht mehr.');
          return null;
        }
      }
      res = await send(entry);
    } catch (e) {
      if (e.status == null || pause(e.status)) return false;
      let message = e.message;
      if (e.status === 404) {
        // Bei einer Korrektur kann auch nur die Tankung gelöscht sein.
        message = entry.serverId
          ? await car(entry.carId).then(c => c?.createdAt && REF_GONE, c => c.status === 404 && CAR_GONE)
          : CAR_GONE;
        if (!message) return false;
      }
      await reject(entry, message);
      return null;
    }
    if (!res?.id) return false;
    // Währenddessen korrigiert: der Eintrag bleibt und ändert die Tankung.
    await store.change(entry.key, now => {
      if (!now) return undefined;
      return now.rev === entry.rev ? null : { ...now, serverId: res.id };
    });
    return true;
  }

  return {
    add: (entry, userId) => store.change(entry.key, () => ({ at: Date.now(), ...entry, userId, rev: 1, error: '' })),
    async update(key, input) {
      let found = false;
      await store.change(key, now => {
        found = !!now;
        return now && { ...now, input, rev: now.rev + 1, error: '' };
      });
      if (!found) throw new Error('Diese Tankung wurde inzwischen übertragen oder verworfen. Bitte im Tankbuch prüfen.');
    },
    remove: key => store.change(key, () => null),
    // Sendet der Reihe nach. Einträge mit Fehlermeldung warten auf eine
    // Korrektur; verworfen wird nie etwas. Liefert die Zahl der übertragenen.
    flush: userId => lock(async () => {
      let count = 0;
      const own = (await store.all()).filter(e => e.userId === userId).sort((a, b) => a.at - b.at);
      for (const { key } of own) {
        // Frisch lesen: ein anderer Tab kann gesendet oder verworfen haben.
        const entry = await store.get(key);
        if (!entry || entry.error || entry.userId !== userId) continue;
        const done = await transfer(entry, userId);
        if (done === false) break;
        if (done) count++;
      }
      return count;
    }),
  };
}
