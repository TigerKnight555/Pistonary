// Farbschema: reine Rechnungen und das Auslesen der Farben aus einem Fahrzeugfoto.

export const PRESETS = [
  ['Pistonary', '#1f5f8b', '#d9822b', '#3a9a72'], ['BMW Blau', '#1f2937', '#3b82f6', '#60a5fa'],
  ['Mercedes Silber', '#374151', '#9ca3af', '#d1d5db'], ['Ferrari Rot', '#7f1d1d', '#dc2626', '#f87171'],
  ['Audi Rot', '#991b1b', '#ef4444', '#fca5a5'], ['Porsche Gelb', '#92400e', '#f59e0b', '#fcd34d'],
  ['Lamborghini Grün', '#14532d', '#16a34a', '#4ade80'], ['McLaren Orange', '#c2410c', '#ea580c', '#fb923c'],
  ['Bentley Violett', '#581c87', '#8b5cf6', '#c4b5fd'],
];

export const DEFAULT_COLORS = { primary: PRESETS[0][1], secondary: PRESETS[0][2], accent: PRESETS[0][3] };

// Kartenfläche je Design (wie in app.css); darauf müssen die Farben lesbar sein.
export const SURFACE = { light: '#ffffff', dark: '#1d2320' };

const rgbOf = h => [1, 3, 5].map(i => parseInt(h.slice(i, i + 2), 16));

export function lum(hex) {
  const [r, g, b] = rgbOf(hex).map(v => {
    v /= 255;
    return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
}

export function contrast(a, b) {
  const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
}

export function rgb2hsl(r, g, b) {
  r /= 255; g /= 255; b /= 255;
  const mx = Math.max(r, g, b), mn = Math.min(r, g, b), l = (mx + mn) / 2;
  if (mx === mn) return [0, 0, l];
  const d = mx - mn, s = l > 0.5 ? d / (2 - mx - mn) : d / (mx + mn);
  const h = mx === r ? (g - b) / d + (g < b ? 6 : 0) : mx === g ? (b - r) / d + 2 : (r - g) / d + 4;
  return [h / 6, s, l];
}

export function hsl2hex(h, s, l) {
  const f = n => {
    const k = (n + h * 12) % 12, a = s * Math.min(l, 1 - l);
    const c = l - a * Math.max(-1, Math.min(k - 3, 9 - k, 1));
    return Math.round(c * 255).toString(16).padStart(2, '0');
  };
  return `#${f(0)}${f(8)}${f(4)}`;
}

// Hellt auf dunklem Grund auf bzw. dunkelt auf hellem ab, bis der Kontrast reicht.
export function readable(hex, background, min, ok = c => contrast(c, background) >= min) {
  if (ok(hex)) return hex;
  const up = lum(background) < 0.5;
  const [h, s, start] = rgb2hsl(...rgbOf(hex));
  let out = hex;
  for (let l = start; !ok(out) && l >= 0 && l <= 1; l += up ? 0.02 : -0.02) out = hsl2hex(h, s, l);
  return out;
}

// Wie in app.css der aktive Navigationspunkt: 14 % der Farbe auf der Karte.
const navTint = (hex, surface) => {
  const [a, b] = [rgbOf(hex), rgbOf(surface)];
  return `#${a.map((v, i) => Math.round(0.14 * v + 0.86 * b[i]).toString(16).padStart(2, '0')).join('')}`;
};

const INK_DARK = '#10140f';

// CSS-Variablen für ein Design. Die Statusfarben (--ok, --warn, --bad) bleiben.
export function brandVars(colors, mode) {
  const bg = SURFACE[mode];
  // Auch als Textfarbe, auf der Karte und auf dem getönten Navigationspunkt.
  const brand = readable(colors.primary, bg, 4.5, c => contrast(c, bg) >= 4.5 && contrast(c, navTint(c, bg)) >= 4.5);
  return {
    '--brand': brand,
    '--brand-2': readable(colors.secondary, bg, 3),
    '--brand-3': readable(colors.accent, bg, 3),
    '--brand-ink': contrast('#ffffff', brand) >= contrast(INK_DARK, brand) ? '#ffffff' : INK_DARK,
  };
}

export const themeValue = (theme, colors) => ({
  theme,
  light: colors ? brandVars(colors, 'light') : null,
  dark: colors ? brandVars(colors, 'dark') : null,
});

// Häufigste kräftige Farbe (Lack) gewinnt; zur Bildmitte hin zählt ein Pixel mehr
// (dort steht meist das Auto). null, wenn zu wenig Farbe da ist (graues Auto).
export function colorsFromPixels(d, width, height) {
  const buckets = {};
  let total = 0;
  for (let i = 0; i < d.length; i += 4) {
    const px = (i / 4) % width, py = Math.floor(i / 4 / width);
    const weight = Math.exp(-(((px - width / 2) / (width * 0.3)) ** 2) - (((py - height * 0.55) / (height * 0.25)) ** 2));
    total += weight;
    const [h, s, l] = rgb2hsl(d[i], d[i + 1], d[i + 2]);
    if (l < 0.1 || l > 0.93 || s < 0.2) continue;
    const k = Math.round(h * 18) % 18;
    const e = (buckets[k] ??= { k, n: 0, r: 0, g: 0, b: 0, s: 0, c: 0 });
    e.n += weight; e.c++; e.r += d[i]; e.g += d[i + 1]; e.b += d[i + 2]; e.s += s;
  }
  const list = Object.values(buckets)
    .map(e => ({ k: e.k, n: e.n, rgb: [e.r / e.c, e.g / e.c, e.b / e.c], w: e.n * (0.4 + e.s / e.c) }))
    .sort((a, z) => z.w - a.w);
  if (!list.length || list[0].n < total * 0.15) return null;
  const [h, s] = rgb2hsl(...list[0].rgb);
  const distance = x => Math.min(Math.abs(x.k - list[0].k), 18 - Math.abs(x.k - list[0].k));
  const second = list.find(x => distance(x) > 2 && x.n >= total * 0.02);
  const [h2, s2] = second ? rgb2hsl(...second.rgb) : [(h + 0.08) % 1, s];
  return {
    primary: hsl2hex(h, Math.max(0.4, s), 0.36),
    secondary: hsl2hex(h2, Math.max(0.45, s2), 0.5),
    accent: hsl2hex(h, Math.max(0.4, s), 0.6),
  };
}

export async function extractColors(url) {
  const img = new Image();
  img.src = url;
  await img.decode();
  const width = 48, height = Math.max(1, Math.round((48 * img.height) / img.width));
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  ctx.drawImage(img, 0, 0, width, height);
  return colorsFromPixels(ctx.getImageData(0, 0, width, height).data, width, height);
}
