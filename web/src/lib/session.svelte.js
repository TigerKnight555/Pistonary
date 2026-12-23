// Angemeldeter Benutzer samt Einstellungen (Quelle ist der Server).
import { api } from './api.js';
import { createPatcher } from './settings.js';

let user = $state(null);
let notice = $state('');

export const session = {
  get user() {
    return user;
  },
  set user(u) {
    user = u;
  },
  // Hinweis auf der Anmeldeseite.
  get notice() {
    return notice;
  },
  set notice(text) {
    notice = text;
  },
  get settings() {
    return user?.settings;
  },
};

export const patchSettings = createPatcher({
  get: () => user,
  set: u => (user = u),
  send: changes => api.patch('/api/settings', changes),
  load: () => api.get('/api/auth/me'),
});
