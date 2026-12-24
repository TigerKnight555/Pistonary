<script>
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { resource } from '../../lib/resource.svelte.js';
  import { catalogForm, catalogInput } from '../../lib/parts.js';
  import { legacyType } from '../../lib/maint.js';
  import Dialog from '../../components/Dialog.svelte';

  // entry: vorhandenes Teil; preset: Vorbelegung für ein neues.
  let { car, entry = null, preset = {}, onsaved, onclose } = $props();

  let f = $state(untrack(() => catalogForm(entry, preset)));
  const types = resource(() => `/api/cars/${car.id}/maintenance/types`);
  let error = $state('');
  let busy = $state(false);
  let open = $state(true);

  async function run(request) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await request();
      open = false;
      onsaved();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  function save() {
    const input = catalogInput(f);
    if (!input.name) {
      error = 'Bitte eine Bezeichnung angeben.';
      return;
    }
    run(() => (entry ? api.put(`/api/catalog/${entry.id}`, input) : api.post(`/api/cars/${car.id}/catalog`, input)));
  }

  function remove() {
    run(() => api.del(`/api/catalog/${entry.id}`));
  }
</script>

<Dialog {open} title={entry ? 'Teil bearbeiten' : 'Teil anlegen'} onsubmit={save} {onclose}>
  <p class="small muted" style="margin:0">{car.manufacturer} {car.model}{car.modelCode ? ` · ${car.modelCode}` : ''}</p>
  <div class="fgrid">
    <label class="f"><span class="req">Bezeichnung</span><input type="text" maxlength="100" placeholder="z. B. Ölfilter" bind:value={f.name}></label>
    {#if types.data}
      <label class="f">
        <span>Gehört zu Wartungsart</span>
        <select bind:value={f.typeId}>
          <option value="">Keine</option>
          {#each types.data.filter(t => !legacyType(t) || t.id === entry?.typeId) as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
        </select>
      </label>
    {/if}
    <label class="f"><span>Originalnummer (Hersteller)</span><input type="text" maxlength="60" bind:value={f.oemNo}></label>
  </div>
  <div>
    <div class="label" style="margin-bottom:6px">Alternativen</div>
    <div class="swl">
      {#each f.numbers as n, i}
        <div class="alt">
          <input type="text" maxlength="60" aria-label="Marke {i + 1}" placeholder="Marke" bind:value={n.brand}>
          <input type="text" maxlength="60" aria-label="Alternativnummer {i + 1}" placeholder="Nummer" bind:value={n.number}>
          <button type="button" class="icon-btn" aria-label="Alternative {i + 1} entfernen" onclick={() => f.numbers.splice(i, 1)}>✕</button>
        </div>
      {/each}
    </div>
    <button type="button" class="btn small" style="margin-top:6px" onclick={() => f.numbers.push({ brand: '', number: '' })}>+ Alternative</button>
  </div>
  <label class="f"><span>Notiz</span><input type="text" maxlength="500" placeholder="z. B. Anzugsmoment" bind:value={f.notes}></label>
  <p class="small muted" style="margin:0">Pistonary prüft die Nummern nicht, sie stammen von dir.</p>
  {#if types.error}<div class="errline">{types.error}</div>{/if}
  <div class="errline" role="alert">{error}</div>
  {#snippet actions()}
    {#if entry}<button type="button" class="btn danger left" onclick={remove} disabled={busy}>Löschen</button>{/if}
    <button type="button" class="btn" onclick={() => (open = false)}>Abbrechen</button>
    <!-- Erst mit geladener Art-Liste speichern, sonst fehlt die Auswahl. -->
    <button type="submit" class="btn primary" disabled={busy || !types.data}>Speichern</button>
  {/snippet}
</Dialog>

<style>
  .alt { display: grid; grid-template-columns: 1fr 1.5fr auto; gap: 6px; align-items: center; }
  .alt input { min-width: 0; }
</style>
