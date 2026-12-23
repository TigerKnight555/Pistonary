<script>
  import { api } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { resource } from '../../lib/resource.svelte.js';
  import { shopSuggestions } from '../../lib/parts.js';

  // Je Fahrzeug neu aufbauen ({#key car.id}), damit Eingaben nicht mitwandern.
  let { car, overview, todos } = $props();

  const today = new Date().toLocaleDateString('sv-SE');
  const shopping = resource(() => `/api/cars/${car.id}/shopping`);
  const catalog = resource(() => `/api/cars/${car.id}/catalog`);
  const items = $derived(shopping.data ?? []);
  const suggestions = $derived(
    shopping.data && catalog.data && overview
      ? shopSuggestions({ entries: overview.types, visits: overview.visits, catalog: catalog.data, items, todos: todos ?? [], today })
      : [],
  );

  let name = $state('');
  let partNo = $state('');
  let error = $state('');
  let busy = $state(false);

  async function run(work) {
    if (busy) return false;
    busy = true;
    error = '';
    try {
      await work();
      return true;
    } catch (e) {
      error = e.message;
      return false;
    } finally {
      await shopping.reload(); // sonst lassen sich Vorschläge doppelt hinzufügen
      busy = false;
      quick.saved();
    }
  }

  const post = (item, carId = car.id) => api.post(`/api/cars/${carId}/shopping`, item);
  const toggle = (i, done) => run(() => api.put(`/api/shopping/${i.id}`, { name: i.name, partNo: i.partNo, done, typeId: i.typeId }));
  const remove = i => run(() => api.del(`/api/shopping/${i.id}`));
  const clear = () => run(() => api.del(`/api/cars/${car.id}/shopping/done`));
  const addAll = list => {
    const carId = car.id; // ein Fahrzeugwechsel darf die Schleife nicht umlenken
    return run(async () => { for (const item of list) await post(item, carId); });
  };

  async function add(e) {
    e.preventDefault();
    if (name.trim() && (await run(() => post({ name, partNo, done: false, typeId: null })))) name = partNo = '';
  }
</script>

<section class="card">
  <header>
    <div>
      <h2>Einkaufsliste</h2>
      <div class="small muted">Teile, die du für die nächsten Arbeiten brauchst</div>
    </div>
    {#if items.some(i => i.done)}<button type="button" class="btn small" onclick={clear} disabled={busy}>Erledigte entfernen</button>{/if}
  </header>
  {#if shopping.error}<div class="errline">{shopping.error}</div>{/if}
  {#if !shopping.data}
    {#if !shopping.error}<p class="muted">Wird geladen …</p>{/if}
  {:else}
    <div class="swl">
      {#each items as i (i.id)}
        <div class="row item">
          <label class="check" class:done={i.done}>
            <input type="checkbox" checked={i.done} disabled={busy} onchange={e => toggle(i, e.currentTarget.checked)}>
            <span>{i.name}{#if i.partNo} <span class="small muted">{i.partNo}</span>{/if}</span>
          </label>
          <button type="button" class="icon-btn" aria-label="{i.name} entfernen" onclick={() => remove(i)} disabled={busy}>✕</button>
        </div>
      {:else}
        <p class="small muted" style="margin:0">Liste ist leer.</p>
      {/each}
    </div>
    {#each suggestions as s (s.typeId)}
      <div class="remain none" style="margin-top:10px">
        <div class="row" style="justify-content:space-between">
          <span><strong>Für {s.label}:</strong> {s.items.map(i => (i.partNo ? `${i.name} (${i.partNo})` : i.name)).join(', ')}</span>
          <button type="button" class="btn small" onclick={() => addAll(s.items)} disabled={busy}>Hinzufügen</button>
        </div>
      </div>
    {/each}
    {#if suggestions.length > 1}
      <button type="button" class="btn small" style="margin-top:8px" onclick={() => addAll(suggestions.flatMap(s => s.items))} disabled={busy}>Alle Vorschläge hinzufügen</button>
    {/if}
    <form class="row add" novalidate onsubmit={add}>
      <input type="text" placeholder="Teil oder Material" aria-label="Teil oder Material" maxlength="100" bind:value={name}>
      <input type="text" placeholder="Teilenr." aria-label="Teilenummer" maxlength="60" bind:value={partNo}>
      <button type="submit" class="btn" aria-label="Auf die Einkaufsliste" disabled={busy}>+</button>
    </form>
    <p class="small muted" style="margin:6px 0 0">Wird ein Teil beim Erfassen einer Wartung verbaut, hakt Pistonary es hier automatisch ab.</p>
  {/if}
  <div class="errline" role="alert">{error}</div>
</section>

<style>
  .item { justify-content: space-between; flex-wrap: nowrap; }
  .item .check { min-width: 0; overflow-wrap: anywhere; }
  .done { text-decoration: line-through; opacity: .6; }
  .add { margin-top: 10px; flex-wrap: nowrap; }
  .add input { min-width: 0; flex: 1; }
  .add input:first-child { flex: 2; }
</style>
