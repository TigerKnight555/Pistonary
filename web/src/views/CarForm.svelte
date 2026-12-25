<script>
  import { session } from '../lib/session.svelte.js';
  import { onDestroy, onMount, untrack } from 'svelte';
  import { api } from '../lib/api.js';
  import { go } from '../lib/router.svelte.js';
  import { parseDecimal, ps2kw, kw2ps, MI } from '../lib/format.js';
  import { carFacts, emptyForm, toForm, toInput } from '../lib/carform.js';
  import { UNREC } from '../lib/maint.js';
  import { carImageUrl, saveNewCar, shrinkImage } from '../lib/image.js';
  import CarImage from '../components/CarImage.svelte';
  import { deleteCarText, isMember } from '../lib/share.js';

  // id: 'new' oder ID als String; ondirty meldet ungespeicherte Änderungen.
  let { id, ondirty, mayLeave } = $props();
  const isNew = $derived(id === 'new');

  let options = $state({ fuels: [], transmissions: [] });
  let f = $state(emptyForm(undefined, session.settings.unit));
  let car = null; // geladener Datensatz beim Bearbeiten
  let member = $state(false); // mit mir geteilt: Stammdaten nur ansehen
  let ownerName = $state('');
  let editing = $state(untrack(() => id === 'new')); // sonst Übersicht
  let error = $state('');
  let busy = $state(false);
  let loaded = $state(untrack(() => id === 'new')); // Formular erst nach erfolgreichem Laden zeigen
  let saved = $state(untrack(() => (id === 'new' ? JSON.stringify(f) : '')));

  // Beim Bearbeiten wird ein Bild sofort gespeichert. Beim Anlegen wartet es
  // in pending, bis das Fahrzeug existiert.
  let imageVersion = $state(null);
  let pending = $state(null); // { blob, url }
  let imageBusy = $state(false);
  let imageError = $state('');
  let createdId = null; // angelegt, aber der Bild-Upload schlug fehl
  const dirty = $derived(loaded && (JSON.stringify(f) !== saved || !!pending));
  $effect(() => ondirty?.(dirty));
  const preview = $derived(pending?.url ?? carImageUrl({ id, imageVersion }));

  let destroyed = false; // nach dem Verlassen keine Objekt-URL mehr anlegen
  function setPending(blob) {
    if (pending) URL.revokeObjectURL(pending.url);
    pending = blob && !destroyed ? { blob, url: URL.createObjectURL(blob) } : null;
  }
  onDestroy(() => {
    destroyed = true;
    setPending(null);
  });

  async function pickImage(e) {
    const input = e.currentTarget;
    const file = input.files[0];
    input.value = ''; // dieselbe Datei darf erneut gewählt werden
    if (!file) return;
    imageError = '';
    imageBusy = true;
    try {
      const blob = await shrinkImage(file);
      if (isNew) setPending(blob);
      else imageVersion = (await api.upload(`/api/cars/${id}/image`, blob)).imageVersion;
    } catch (err) {
      imageError = err.message;
    } finally {
      imageBusy = false;
    }
  }

  async function removeImage() {
    if (!confirm('Fahrzeugbild entfernen?')) return;
    imageError = '';
    if (isNew) return setPending(null);
    imageBusy = true;
    try {
      await api.del(`/api/cars/${id}/image`);
      imageVersion = null;
    } catch (err) {
      imageError = err.message;
    } finally {
      imageBusy = false;
    }
  }

  onMount(async () => {
    try {
      options = await api.get('/api/cars/options');
      if (!isNew) {
        car = await api.get(`/api/cars/${id}`);
        member = isMember(car);
        ownerName = car.ownerName;
        f = toForm(car);
        imageVersion = car.imageVersion;
        saved = JSON.stringify(f);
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

  function cancel() {
    f = JSON.parse(saved);
    error = '';
    editing = false;
  }

  async function save(e) {
    e.preventDefault();
    if (mayLeave && !mayLeave()) return;
    error = '';
    busy = true;
    try {
      const input = toInput(f, car);
      if (isNew) await saveNewCar(api, { id: createdId, input, image: pending?.blob });
      else await api.put(`/api/cars/${id}`, input);
      go('/garage', { force: true });
    } catch (err) {
      createdId = err.carId ?? createdId;
      error = err.message;
    } finally {
      busy = false;
    }
  }

  async function remove() {
    try {
      // Frisch: die Zahl der Mitbenutzer kann sich geändert haben.
      if (prompt(deleteCarText(await api.get(`/api/cars/${id}`))) !== 'LÖSCHEN') return;
      await api.del(`/api/cars/${id}`);
      go('/garage', { force: true });
    } catch (err) {
      error = err.message;
    }
  }
</script>

{#if !loaded}
  <div class="errline">{error}</div>
{:else}
{#if !editing}
<section class="card view">
  {#if member}<p class="muted" style="margin:0">Die Stammdaten und das Bild kann nur {ownerName} ändern.</p>{/if}
  <div class="cols">
    {#if preview}<div class="imgfield"><CarImage src={preview} alt={`${f.manufacturer} ${f.model}`} /></div>{/if}
    <dl class="kv">{#each carFacts(f) as [label, text] (label)}<dt>{label}</dt><dd>{text}</dd>{/each}</dl>
  </div>
  {#if f.notes}<div><div class="label">Notizen</div><p class="notes">{f.notes}</p></div>{/if}
  {#if !member}<div><button type="button" class="btn primary" onclick={() => (editing = true)}>Bearbeiten</button></div>{/if}
</section>
{:else}
<form class="card" style="display:flex;flex-direction:column;gap:14px" novalidate onsubmit={save}>
  <div class="plain">
  <div class="imgfield">
    <CarImage src={preview} alt={`${f.manufacturer} ${f.model}`.trim() || 'Fahrzeugbild'} />
    <div class="row">
      <label class="btn filebtn" class:disabled={imageBusy || busy}>
        {imageBusy ? 'Bild wird verarbeitet …' : 'Bild wählen'}
        <input type="file" accept="image/*" disabled={imageBusy || busy} onchange={pickImage}>
      </label>
      {#if preview}
        <button type="button" class="btn danger" disabled={imageBusy || busy} onclick={removeImage}>Bild entfernen</button>
      {/if}
    </div>
    <div class="errline" role="alert">{imageError}</div>
  </div>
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
    <label class="f"><span>Kaufpreis (€)</span><input bind:value={f.purchasePrice} type="number" min="0" step="0.01" inputmode="decimal"></label>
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
  <label class="f">
    <span>Link zum Originalteilekatalog</span>
    <input type="text" inputmode="url" autocapitalize="off" spellcheck="false" maxlength="500" placeholder="https://…" bind:value={f.catalogUrl}>
  </label>
  <label class="f"><span>Notizen</span><textarea bind:value={f.notes}></textarea></label>
  </div>
  <div class="errline">{error}</div>
  <div class="row">
    <button class="btn primary" type="submit" disabled={busy || imageBusy}>{isNew ? 'Fahrzeug anlegen' : 'Änderungen speichern'}</button>
    {#if !isNew}
      <button type="button" class="btn" disabled={busy || imageBusy} onclick={cancel}>Abbrechen</button>
      <button type="button" class="btn danger" style="margin-left:auto" onclick={remove}>Fahrzeug löschen</button>
    {/if}
  </div>
</form>
{/if}
{/if}

<style>
  .view { display: flex; flex-direction: column; gap: 14px; }
  .cols { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(260px, 100%), 1fr)); gap: 18px; align-items: start; }
  .cols .kv { margin: 0; max-width: 480px; gap: 8px 12px; font-size: .95rem; }
  .notes { margin: 4px 0 0; white-space: pre-wrap; overflow-wrap: anywhere; }
  .plain { min-width: 0; display: flex; flex-direction: column; gap: 14px; }
</style>
