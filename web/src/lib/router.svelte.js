// Minimaler Hash-Router: #/garage, #/cars/12. Kein Server-Fallback nötig.
let path = $state(location.hash.slice(1) || '/');
window.addEventListener('hashchange', () => {
  path = location.hash.slice(1) || '/';
});

export const route = {
  get path() {
    return path;
  },
};

export function go(p) {
  location.hash = p;
}
