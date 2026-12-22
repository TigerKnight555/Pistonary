<script>
  import { api } from '../lib/api.js';
  import { num, eur, fdate } from '../lib/format.js';
  import { parseRefuelings, dropDuplicates } from '../lib/csv.js';
  import Dialog from '../components/Dialog.svelte';

  let { car, onimported, onclose } = $props();

  let open = $state(true);
  let parsed = $state(null); // Ergebnis von parseRefuelings
  let fileName = $state('');
  let error = $state('');
  let busy = $state(false);

  async function pick(e) {
    error = '';
    parsed = null;
    const file = e.currentTarget.files?.[0];
    if (!file) return;
    fileName = file.name;
    try {
      const res = parseRefuelings(await file.text(), car.odoUnit);
      if (!res.error) {
        // Frisch laden, damit die Liste sicher zu diesem Fahrzeug gehört.
        Object.assign(res, dropDuplicates(res.items, await api.get(`/api/cars/${car.id}/refuelings`)));
      }
      parsed = res;
    } catch (err) {
      error = err.status ? err.message : 'Die Datei konnte nicht gelesen werden.';
    }
  }

  async function doImport() {
    if (!parsed?.items?.length) return;
    error = '';
    busy = true;
    try {
      const res = await api.post(`/api/cars/${car.id}/refuelings/batch`, { items: parsed.items });
      open = false;
      onimported(res.imported);
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title="CSV importieren" onsubmit={doImport} {onclose}>
  <p class="small muted" style="margin:0">
    Erwartet werden mindestens die Spalten Datum, Kilometerstand, Liter und Preis. Trenner Semikolon oder Komma, deutsche und englische Zahlen sind möglich.
  </p>
  <label class="f"><span>CSV-Datei</span><input type="file" accept=".csv,text/csv,text/plain" onchange={pick}></label>
  {#if parsed?.error}
    <div class="errline">{parsed.error}</div>
    {#if parsed.columns}<p class="small muted" style="margin:0">Gefundene Spalten: {parsed.columns.join(', ')}</p>{/if}
  {:else if parsed}
    <p style="margin:0">
      <strong>{parsed.items.length}</strong> von {parsed.total} Zeilen aus {fileName} werden zu {car.manufacturer} {car.model} hinzugefügt.
    </p>
    {#if parsed.skipped}
      <p class="small muted" style="margin:0">{parsed.skipped} schon vorhandene übersprungen</p>
    {/if}
    {#if parsed.errors.length}
      <div class="warnline">
        {parsed.errors.length} {parsed.errors.length === 1 ? 'Zeile wird' : 'Zeilen werden'} übersprungen:
        {#each parsed.errors.slice(0, 5) as m}<div>{m}</div>{/each}
        {#if parsed.errors.length > 5}<div>… und {parsed.errors.length - 5} weitere</div>{/if}
      </div>
    {/if}
    {#if parsed.items.length}
      <div class="tablewrap">
        <table>
          <thead><tr><th>Datum</th><th class="n">km</th><th class="n">Liter</th><th class="n">Preis</th><th>Typ</th></tr></thead>
          <tbody>
            {#each parsed.items.slice(0, 10) as r}
              <tr style="cursor:default">
                <td>{fdate(r.date)}</td><td class="n">{num(r.mileageKm, 0)}</td><td class="n">{num(r.liters, 2)}</td>
                <td class="n">{eur(r.priceCents)}</td><td>{r.partial ? 'Teil' : 'Voll'}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      {#if parsed.items.length > 10}<p class="small muted" style="margin:0">… und {parsed.items.length - 10} weitere</p>{/if}
    {/if}
    <p class="small muted" style="margin:0">Tachostände werden als {car.odoUnit === 'mi' && !parsed.kmHeader ? 'Meilen' : 'Kilometer'} gelesen ({parsed.kmHeader ? 'laut Kopfzeile' : 'Tacho-Einheit des Fahrzeugs'}) und in km gespeichert.</p>
  {/if}
  <div class="errline">{error}</div>
  {#snippet actions()}
    <button type="button" class="btn" onclick={() => (open = false)}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy || !parsed?.items?.length}>Importieren</button>
  {/snippet}
</Dialog>
