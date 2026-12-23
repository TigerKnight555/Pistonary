import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { defineConfig } from 'vite';
import { svelte } from '@sveltejs/vite-plugin-svelte';

// Dateien aus public/, die zur Oberfläche gehören.
const PUBLIC = ['theme.js', 'manifest.webmanifest', 'icon-192.png'];

// Schreibt sw.js mit der Liste der Dateien dieses Builds; die Version ist deren
// Prüfsumme, damit jedes Update den Speicher erneuert.
function serviceWorker() {
  return {
    name: 'pistonary-sw',
    apply: 'build',
    enforce: 'post',
    generateBundle(_, bundle) {
      const hash = createHash('sha256');
      // Schriften nur für lateinische Zeichen vorab, der Rest beim ersten Gebrauch.
      const assets = Object.keys(bundle)
        .filter(f => /\.(js|css)$/.test(f) || /-latin-\d+-normal-.*\.woff2$/.test(f))
        .sort();
      for (const file of assets) hash.update(file);
      hash.update(String(bundle['index.html']?.source ?? ''));
      for (const file of PUBLIC) hash.update(readFileSync(new URL(`public/${file}`, import.meta.url)));
      const template = readFileSync(new URL('src/sw/sw.js', import.meta.url), 'utf8');
      hash.update(template);
      const list = ['/', ...PUBLIC.map(f => `/${f}`), ...assets.map(f => `/${f}`)];
      this.emitFile({
        type: 'asset',
        fileName: 'sw.js',
        source: template
          .replace("'__VERSION__';", `'${hash.digest('hex').slice(0, 16)}';`)
          .replace('= __PRECACHE__;', `= ${JSON.stringify(list)};`),
      });
    },
  };
}

export default defineConfig({
  plugins: [svelte(), serviceWorker()],
  // Im Dev-Modus läuft das Go-Backend separat auf :8080.
  server: { proxy: { '/api': 'http://localhost:8080', '/kalender': 'http://localhost:8080' } },
  build: { outDir: 'dist', emptyOutDir: true },
});
