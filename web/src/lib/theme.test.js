import { test } from 'node:test';
import assert from 'node:assert/strict';
import { PRESETS, SURFACE, brandVars, colorsFromPixels, contrast, themeValue } from './theme.js';

const picture = (rgb, width = 48, height = 32) =>
  new Uint8ClampedArray(Array.from({ length: width * height }, () => [...rgb, 255]).flat());

test('brandVars sind in beiden Designs lesbar', () => {
  const colors = [...PRESETS.map(p => ({ primary: p[1], secondary: p[2], accent: p[3] })),
    { primary: '#000000', secondary: '#ffffff', accent: '#ffff00' }, { primary: '#ffffff', secondary: '#000000', accent: '#000080' }];
  for (const c of colors) {
    for (const mode of ['light', 'dark']) {
      const v = brandVars(c, mode);
      assert.ok(contrast(v['--brand'], SURFACE[mode]) >= 4.5, `${c.primary} ${mode} ${v['--brand']}`);
      assert.ok(contrast(v['--brand-ink'], v['--brand']) >= 4, `Schrift auf ${v['--brand']}`);
      assert.ok(contrast(v['--brand-2'], SURFACE[mode]) >= 2);
      assert.deepEqual(Object.keys(v), ['--brand', '--brand-2', '--brand-3', '--brand-ink']);
    }
  }
});

test('themeValue ohne eigene Farben setzt nichts', () => {
  assert.deepEqual(themeValue('dark', null), { theme: 'dark', light: null, dark: null });
});

test('colorsFromPixels: rotes Auto ergibt Rot, graues nichts', () => {
  const red = colorsFromPixels(picture([200, 20, 20]), 48, 32);
  assert.match(red.primary, /^#[0-9a-f]{6}$/);
  assert.ok(parseInt(red.primary.slice(1, 3), 16) > parseInt(red.primary.slice(3, 5), 16));
  assert.equal(colorsFromPixels(picture([128, 128, 128]), 48, 32), null);
});

// Wie app.css: color-mix(in srgb, var(--brand) 14%, transparent) auf der Karte.
const tint = (a, b) => `#${[1, 3, 5].map(i => Math.round(0.14 * parseInt(a.slice(i, i + 2), 16) + 0.86 * parseInt(b.slice(i, i + 2), 16)).toString(16).padStart(2, '0')).join('')}`;

test('alle Vorlagen: Navigation 4,5:1, Zweitfarbe und Akzent 3:1', () => {
  for (const [name, primary, secondary, accent] of PRESETS) {
    for (const mode of ['light', 'dark']) {
      const v = brandVars({ primary, secondary, accent }, mode);
      const bg = SURFACE[mode];
      assert.ok(contrast(v['--brand'], tint(v['--brand'], bg)) >= 4.5, `${name} ${mode} Navigation`);
      assert.ok(contrast(v['--brand'], bg) >= 4.5, `${name} ${mode}`);
      assert.ok(contrast(v['--brand-2'], bg) >= 3, `${name} ${mode} brand-2`);
      assert.ok(contrast(v['--brand-3'], bg) >= 3, `${name} ${mode} brand-3`);
    }
  }
});
