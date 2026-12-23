// Setzt Design und Farben vor dem ersten Zeichnen (klassisches Skript im <head>,
// damit nichts aufblitzt). Der Server ist die Quelle; hier liegt nur eine Kopie:
// { theme, light: {--brand: …} | null, dark: … | null }
(() => {
  const KEY = 'pistonary.theme';
  const VARS = ['--brand', '--brand-2', '--brand-3', '--brand-ink'];
  const dark = matchMedia('(prefers-color-scheme: dark)');
  let current = null;

  function paint() {
    const root = document.documentElement;
    const theme = current?.theme;
    root.classList.toggle('app-dark', theme === 'dark');
    root.classList.toggle('app-light', theme === 'light');
    const vars = theme === 'dark' || (theme !== 'light' && dark.matches) ? current?.dark : current?.light;
    for (const name of VARS) {
      if (vars?.[name]) root.style.setProperty(name, vars[name]);
      else root.style.removeProperty(name);
    }
  }

  // null = Standard (abgemeldet)
  window.pistonaryTheme = next => {
    current = next;
    try {
      if (next) localStorage.setItem(KEY, JSON.stringify(next));
      else localStorage.removeItem(KEY);
    } catch {
      // gesperrter Speicher: dann ohne Vorab-Farben
    }
    paint();
  };

  dark.addEventListener('change', paint);
  try {
    current = JSON.parse(localStorage.getItem(KEY));
  } catch {
    current = null;
  }
  paint();
})();
