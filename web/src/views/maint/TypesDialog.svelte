<script>
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { groupEntries, intervalText, legacyType, listedType, trackedSelection } from '../../lib/maint.js';
  import Dialog from '../../components/Dialog.svelte';

  let { car, entries, onapply, onclose } = $props();

  let checked = $state(untrack(() => Object.fromEntries(entries.map(e => [e.type.id, e.tracked]))));
  let error = $state('');
  let busy = $state(false);
  let open = $state(true);

  async function save() {
    if (busy) return;
    const typeIds = trackedSelection(entries, checked);
    if (!typeIds) {
      open = false;
      return;
    }
    busy = true;
    error = '';
    const id = car.id;
    try {
      onapply(id, await api.put(`/api/cars/${id}/maintenance/tracked`, { typeIds }));
      open = false;
      onclose();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title="Arten auswählen" onsubmit={save} {onclose}>
  <p class="small muted" style="margin:0">Für {car.manufacturer} {car.model} ({car.fuel || '–'}, {car.transmission || '–'}). Abgewählte Arten verschwinden aus Übersicht und Erinnerungen, ihre Einträge bleiben im Verlauf.</p>
  {#each groupEntries(entries.filter(listedType)) as [group, list] (group)}
    <fieldset style="border:0;padding:0;margin:0">
      <legend class="label" style="margin-bottom:4px">{group}</legend>
      {#each list as e (e.type.id)}
        <label class="check" style="justify-content:space-between;padding:3px 0">
          <span class="name">
            <input type="checkbox" bind:checked={checked[e.type.id]}>
            <span>{e.type.label}
            {#if e.count}<span class="small muted">({e.count === 1 ? '1 Eintrag' : `${e.count} Einträge`})</span>{/if}
            {#if !e.applicable && !legacyType(e.type)}<span class="small muted">(passt nicht zum Fahrzeug)</span>{/if}</span>
          </span>
          <span class="chip">{e.type.key === 'tire_change' ? 'saisonal' : intervalText(e.defaultInterval.km, e.defaultInterval.months, car.odoUnit)}</span>
        </label>
      {/each}
    </fieldset>
  {/each}
  <div class="errline" role="alert">{error}</div>
  {#snippet actions()}
    <button type="button" class="btn" onclick={() => (open = false)}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
  {/snippet}
</Dialog>

<style>
  .name { display: flex; gap: 8px; align-items: center; min-width: 0; }
</style>
