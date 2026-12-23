// Reine Helfer der Einstellungen und Benutzerverwaltung.
import { kmToOdo } from './format.js';

// Vorwarnstrecke im Eingabefeld: ganze Zahlen in der gewählten Einheit.
export const soonKmInput = (km, unit) => Math.round(kmToOdo(km, unit));

// SQLite-Zeitstempel (UTC, "JJJJ-MM-TT hh:mm:ss") als deutsches Datum.
export function createdDate(utc) {
  const d = new Date(`${utc.replace(' ', 'T')}Z`);
  return Number.isNaN(d.getTime()) ? '–' : d.toLocaleDateString('de-DE');
}

export const carCount = n => `${n} ${n === 1 ? 'Fahrzeug' : 'Fahrzeuge'}`;

// Änderungen an den Einstellungen nacheinander senden; sofort anzeigen, die
// Antwort gilt erst, wenn keine weitere mehr unterwegs ist. Was beim Wechsel
// des Benutzers noch wartet, verfällt. Nach einem Fehler gilt wieder der Stand
// des Servers, ohne Verbindung der zuletzt bestätigte.
export function createPatcher({ get, set, send, load }) {
  let queue = Promise.resolve();
  let pending = 0;
  let confirmed;
  return function patch(changes) {
    const user = get();
    if (!user) return Promise.resolve();
    const id = user.id;
    if (!pending) confirmed = user.settings;
    set({ ...user, settings: { ...user.settings, ...changes } });
    pending++;
    const current = () => !pending && get()?.id === id;
    const show = settings => current() && set({ ...get(), settings });
    const sent = queue.then(async () => {
      if (get()?.id !== id) {
        pending--;
        return;
      }
      let settings;
      try {
        settings = await send(changes);
      } catch (e) {
        pending--;
        if (current()) {
          let stored = confirmed;
          try {
            const me = await load();
            if (me.id === id) stored = me.settings;
          } catch {
            // ohne Verbindung bleibt der zuletzt bestätigte Stand
          }
          show(stored);
        }
        throw e;
      }
      pending--;
      confirmed = settings;
      show(settings);
    });
    queue = sent.catch(() => {});
    return sent;
  };
}
