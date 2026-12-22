<script>
  import { onMount, untrack } from 'svelte';
  import { api } from '../lib/api.js';
  import { go } from '../lib/router.svelte.js';
  import { parseDecimal, ps2kw, kw2ps, MI } from '../lib/format.js';
  import { emptyForm, toForm, toInput } from '../lib/carform.js';
  import { UNREC } from '../lib/maint.js';
  import PageHead from '../components/PageHead.svelte';

  let { id } = $props(); // 'new' oder ID als String
  const isNew = $derived(id === 'new');

  let options = $state({ fuels: [], transmissions: [] });
  let f = $state(emptyForm());
  let car = null; // geladener Datensatz beim Bearbeiten
  let error = $state('');
  let busy = $state(false);
  let loaded = $state(untrack(() => id === 'new')); // Formular erst nach erfolgreichem Laden zeigen
  let title = $state('Fahrzeug anlegen');

  onMount(async () => {
    try {
      options = await api.get('/api/cars/options');
      if (!isNew) {
        car = await api.get(`/api/cars/${id}`);
        f = toForm(car);
        title = `${car.manufacturer} ${car.model}`;
      }
      loaded = true;
    } catch (e) {
      error = e.message;
    }
  });

  function changePowerUnit(e) {
    const unit = e.currentTarget.value;
    const v = parseDecimal(f.power);
    if (v != null && unit !== f.powerUnit) f.power = unit === 'kW' ? ps2kw(v) : kw2ps(v);
    f.powerUnit = unit;
  }

  function changeOdoUnit(e) {
    const unit = e.currentTarget.value;
    const v = parseDecimal(f.mileage);
    if (v != null && unit !== f.odoUnit) f.mileage = Math.round((unit === 'mi' ? v / MI : v * MI) * 100) / 100;
    f.odoUnit = unit;
  }

  async function save(e) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      const input = toInput(f, car);
      if (isNew) await api.post('/api/cars', input);
      else await api.put(`/api/cars/${id}`, input);
      go('/garage');
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  async function remove() {
    const answer = prompt(`${f.manufacturer} ${f.model} wird endgültig gelöscht. Zur Bestätigung LÖSCHEN eingeben.`);
    if (answer !== 'LÖSCHEN') return;
    try {
      await api.del(`/api/cars/${id}`);
      go('/garage');
    } catch (err) {
      error = err.message;
    }
  }
</script>

<PageHead {title}>
  <button class="btn" type="button" onclick={() => go('/garage')}>Zurück</button>
</PageHead>

{#if !loaded}
  <div class="errline">{error}</div>
{:else}
<form class="card" style="display:flex;flex-direction:column;gap:14px" novalidate onsubmit={save}>
  <div class="fgrid">
    <label class="f"><span class="req">Hersteller</span><input bind:value={f.manufacturer} type="text"></label>
    <label class="f"><span class="req">Modell</span><input bind:value={f.model} type="text"></label>
    <label class="f"><span>Baujahr</span><input bind:value={f.year} type="number" min="1885" max="2100"></label>
    <label class="f"><span>Kennzeichen</span><input bind:value={f.plate} type="text" placeholder="B-PS 1234"></label>
    <label class="f">
      <span>Leistung</span>
      <div class="row" style="flex-wrap:nowrap">
        <input bind:value={f.power} type="number" min="0">
        <select style="width:90px" value={f.powerUnit} onchange={changePowerUnit}>
          <option>PS</option><option>kW</option>
        </select>
      </div>
    </label>
    <label class="f"><span>Hubraum (ccm)</span><input bind:value={f.engineCcm} type="number" min="0"></label>
    <label class="f">
      <span>Kraftstoff</span>
      <select bind:value={f.fuel}>
        <option value="">–</option>
        {#each options.fuels as o}<option>{o}</option>{/each}
      </select>
    </label>
    <label class="f">
      <span>Getriebe</span>
      <select bind:value={f.transmission}>
        <option value="">–</option>
        {#each options.transmissions as o}<option>{o}</option>{/each}
      </select>
    </label>
    <label class="f"><span>Gekauft am</span><input bind:value={f.purchaseDate} type="date"></label>
    <label class="f">
      <span>Tacho zeigt</span>
      <select value={f.odoUnit} onchange={changeOdoUnit}>
        <option value="km">Kilometer</option>
        <option value="mi">Meilen (z. B. US-Modell)</option>
      </select>
    </label>
    <label class="f">
      <span>Tachostand beim Kauf ({f.odoUnit === 'mi' ? 'Meilen' : 'km'})</span>
      <input bind:value={f.mileage} type="number" min="0" step="any">
    </label>
    <label class="f"><span>Kfz-Steuer pro Jahr (€)</span><input bind:value={f.tax} type="number" min="0" step="0.01" inputmode="decimal"></label>
    <label class="f"><span>Versicherung pro Jahr (€)</span><input bind:value={f.insurance} type="number" min="0" step="0.01" inputmode="decimal"></label>
  </div>
  <label class="f">
    <span>Wartungen ohne Eintrag</span>
    <select bind:value={f.unrecordedDefault}>
      {#each Object.entries(UNREC) as [k, l]}<option value={k}>{l}</option>{/each}
    </select>
  </label>
  <label class="f"><span>Notizen</span><textarea bind:value={f.notes}></textarea></label>
  <div class="errline">{error}</div>
  <div class="row">
    <button class="btn primary" type="submit" disabled={busy}>{isNew ? 'Fahrzeug anlegen' : 'Änderungen speichern'}</button>
    {#if !isNew}
      <button type="button" class="btn danger" style="margin-left:auto" onclick={remove}>Fahrzeug löschen</button>
    {/if}
  </div>
</form>
{/if}
