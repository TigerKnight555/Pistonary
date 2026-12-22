// localStorage ohne Ausnahmen: ohne Speicher läuft alles weiter, nur ohne Merken.
export const store = {
  get(key) {
    try {
      return localStorage.getItem(key);
    } catch {
      return null;
    }
  },
  set(key, value) {
    try {
      localStorage.setItem(key, String(value));
    } catch {
      // gesperrter oder voller Speicher
    }
  },
};
