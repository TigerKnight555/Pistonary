<script>
  import { api } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { resource } from '../../lib/resource.svelte.js';
  import { EQUIPMENT_STATES, openSuggestions } from '../../lib/garage.js';

  let { car } = $props();

  const equipment = resource(() => `/api/cars/${car.id}/equipment`);
  let name = $state('');
  let error = $state('');
  let busy = $state(false);

  async function run(request) {
    if (busy) return false;
    busy = true;
    error = '';
    try {
      await request();
      return true;
    } catch (e) {
      error = e.message;
      return false;
    } finally {
      busy = false;
      quick.saved(); // auch nach Fehlern den gespeicherten Stand zeigen
    }
  }

  const add = n => run(() => api.post(`/api/cars/${car.id}/equipment`, { name: n, state: 'original', note: '' }));
  const change = (e, patch) => run(() => api.put(`/api/equipment/${e.id}`, { name: e.name, state: e.state, note: e.note, ...patch }));
  const remove = e => {
    if (confirm(`„${e.name}“ aus der Ausstattung entfernen?`)) run(() => api.del(`/api/equipment/${e.id}`));
  };

  async function addOwn(ev) {
    ev.preventDefault();
    if (name.trim() && (await add(name))) name = '';
  }
</script>

<section class="card">
  <header>
    <div>
      <h2>Ausstattung</h2>
      <div class="small muted">Pro Eintrag lässt sich festhalten, ob er original, nachgerüstet oder ausgebaut ist.</div>
    </div>
  </header>
  {#if equipment.error}<div class="errline">{equipment.error}</div>{/if}
  <div class="errline" role="alert">{error}</div>
  {#if !equipment.data}
    {#if !equipment.error}<p class="muted">Wird geladen …</p>{/if}
  {:else}
    {#each equipment.data as e (e.id)}
      <div class="row eq">
        <strong>{e.name}</strong>
        <select aria-label="Zustand von {e.name}" value={e.state} onchange={ev => change(e, { state: ev.currentTarget.value })}>
          {#each Object.entries(EQUIPMENT_STATES) as [k, l]}<option value={k}>{l}</option>{/each}
        </select>
        <input type="text" aria-label="Notiz zu {e.name}" placeholder="Notiz, z. B. nachgerüstet 2023" value={e.note} onchange={ev => change(e, { note: ev.currentTarget.value })}>
        <button type="button" class="icon-btn" aria-label="{e.name} entfernen" onclick={() => remove(e)}>✕</button>
      </div>
    {:else}
      <p class="small muted">Noch keine Ausstattung erfasst.</p>
    {/each}
    <div class="label" style="margin:14px 0 6px">Häufige Ausstattung</div>
    <div class="row" style="gap:6px">
      {#each openSuggestions(equipment.data) as n (n)}<button type="button" class="chip" onclick={() => add(n)}>+ {n}</button>{/each}
    </div>
  {/if}
  <form class="row" style="margin-top:12px;flex-wrap:nowrap" novalidate onsubmit={addOwn}>
    <input type="text" aria-label="Eigene Ausstattung" placeholder="Eigene Ausstattung" bind:value={name} style="flex:1;min-width:0">
    <button type="submit" class="btn" disabled={busy}>Hinzufügen</button>
  </form>
</section>

<style>
  .eq { gap: 8px; padding: 8px 0; border-bottom: 1px solid var(--line); }
  .eq strong { flex: 1; min-width: 140px; overflow-wrap: anywhere; }
  .eq select { width: auto; }
  .eq input { flex: 2; min-width: 160px; }
  button.chip { cursor: pointer; color: inherit; }
</style>
