// Angemeldeter Benutzer samt Einstellungen (Quelle ist der Server).
import { api } from './api.js';

let user = $state(null);

export const session = {
  get user() {
    return user;
  },
  set user(u) {
    user = u;
  },
  get settings() {
    return user?.settings;
  },
};

// Änderungen nacheinander senden; sofort anzeigen, die Antwort gilt erst, wenn
// keine weitere mehr unterwegs ist.
let queue = Promise.resolve();
let pending = 0;

export function patchSettings(patch) {
  if (!user) return Promise.resolve();
  const id = user.id;
  user = { ...user, settings: { ...user.settings, ...patch } };
  pending++;
  const sent = queue.then(async () => {
    let settings;
    try {
      settings = await api.patch('/api/settings', patch);
    } finally {
      pending--;
    }
    if (!pending && user?.id === id) user = { ...user, settings };
  });
  queue = sent.catch(() => {});
  return sent;
}
