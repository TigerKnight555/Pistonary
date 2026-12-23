<script>
  import { api } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { resource } from '../../lib/resource.svelte.js';
  import { EQUIPMENT_STATES, openSuggestions } from '../../lib/garage.js';
  import { serialQueue } from '../../lib/queue.js';

  let { car } = $props();

  const equipment = resource(() => `/api/cars/${car.id}/equipment`);
  let name = $state('');
  let error = $state('');
  // Zuletzt gewählter Stand je Eintrag, bis die Liste neu geladen ist: spätere
  // Änderungen bauen darauf auf und das Nachladen setzt kein Feld zurück.
  let drafts = $state({});
  const adding = new Set();
  // Erst nach dem letzten Auftrag neu laden, auch nach Fehlern.
  const queue = serialQueue(() => quick.saved());

  $effect(() => {
    void equipment.data;
    if (!queue.busy) drafts = {};
  });

  async function run(request) {
    try {
      await queue.run(() => {
        error = '';
        return request();
      });
      return true;
    } catch (e) {
      error = e.message;
      return false;
    }
  }

  async function add(n) {
    if (adding.has(n)) return false;
    adding.add(n);
    const ok = await run(() => api.post(`/api/cars/${car.id}/equipment`, { name: n, state: 'original', note: '' }));
    adding.delete(n);
    return ok;
  }
  function change(e, patch) {
    const { name, state, note } = drafts[e.id] ?? e;
    const body = { name, state, note, ...patch };
    drafts[e.id] = body;
    run(() => api.put(`/api/equipment/${e.id}`, body));
  }
  const remove = e => {
    if (confirm(`„${e.name}“ aus der Ausstattung entfernen?`)) run(() => api.del(`/api/equipment/${e.id}`));
  };

  async function addOwn(ev) {
    ev.preventDefault();
    const n = name.trim();
    if (n && (await add(n)) && name.trim() === n) name = '';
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
        <select aria-label="Zustand von {e.name}" value={drafts[e.id]?.state ?? e.state} onchange={ev => change(e, { state: ev.currentTarget.value })}>
          {#each Object.entries(EQUIPMENT_STATES) as [k, l]}<option value={k}>{l}</option>{/each}
        </select>
        <input type="text" aria-label="Notiz zu {e.name}" placeholder="Notiz, z. B. nachgerüstet 2023" value={drafts[e.id]?.note ?? e.note} onchange={ev => change(e, { note: ev.currentTarget.value })}>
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
    <button type="submit" class="btn">Hinzufügen</button>
  </form>
</section>

<style>
  .eq { gap: 8px; padding: 8px 0; border-bottom: 1px solid var(--line); }
  .eq strong { flex: 1; min-width: 140px; overflow-wrap: anywhere; }
  .eq select { width: auto; }
  .eq input { flex: 2; min-width: 160px; }
  button.chip { cursor: pointer; color: inherit; }
</style>
