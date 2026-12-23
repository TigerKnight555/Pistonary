// Abmelden ohne Netz: das Sitzungs-Cookie lebt weiter. Die Abmeldung wird
// gemerkt und nachgeholt, bevor wieder Daten eines Benutzers erscheinen.
import { unreachable } from './api.js';

const KEY = 'pistonary-logout';

export function createLogout(storage, post) {
  const run = async () => {
    try {
      await post();
    } catch (e) {
      if (unreachable(e.status) || e.status >= 500) {
        storage.set(KEY, '1');
        return false;
      }
    }
    storage.set(KEY, '');
    return true;
  };
  return {
    run,
    pending: () => !!storage.get(KEY),
    // true = nichts (mehr) offen.
    finish: async () => !storage.get(KEY) || run(),
    // Eine neue Anmeldung ersetzt das Cookie.
    forget: () => storage.set(KEY, ''),
  };
}
