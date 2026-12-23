// Minimaler Hash-Router: #/garage, #/cars/12. Kein Server-Fallback nötig.
const current = () => location.hash.slice(1) || '/';
let path = $state(current());

// guard(ziel) liefert die Rückfrage vor dem Verlassen oder ''. Ohne Ziel
// (null) geht es um Abmelden, Neuladen oder Schließen.
let guard = null;

export function guardLeave(fn) {
  guard = fn;
  return () => {
    if (guard === fn) guard = null;
  };
}

export function mayLeave(next = null) {
  const question = guard?.(next);
  return !question || confirm(question);
}

// Zurück-Taste, Links und Adresszeile: die Adresse ist hier schon gewechselt.
window.addEventListener('hashchange', () => {
  const next = current();
  if (next === path) return;
  if (mayLeave(next)) path = next;
  else history.pushState(null, '', `#${path}`);
});

window.addEventListener('beforeunload', e => {
  if (guard?.(null)) e.preventDefault();
});

export const route = {
  get path() {
    return path;
  },
};

// force: ohne Rückfrage, z. B. nach dem Speichern.
export function go(p, { force = false } = {}) {
  if (p === path || (!force && !mayLeave(p))) return;
  path = p;
  location.hash = p;
}
