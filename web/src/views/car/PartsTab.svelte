<script>
  import { quick } from '../../lib/quick.svelte.js';
  import { resource } from '../../lib/resource.svelte.js';
  import { eur, fdate, num } from '../../lib/format.js';
  import { copyText } from '../../lib/clipboard.js';
  import { usedParts, inCatalog, matches, catalogTexts } from '../../lib/parts.js';
  import ShopCard from '../dash/ShopCard.svelte';
  import CatalogDialog from './CatalogDialog.svelte';

  let { car } = $props();

  const catalog = resource(() => `/api/cars/${car.id}/catalog`);
  const overview = resource(() => `/api/cars/${car.id}/maintenance`);
  const todos = resource(() => `/api/cars/${car.id}/todos`);

  let query = $state('');
  let dlg = $state(null); // { entry, preset }
  let note = $state('');

  const typeLabel = id => overview.data?.types.find(e => e.type.id === id)?.type.label ?? '';
  const used = $derived(usedParts(overview.data?.visits ?? []));
  const entries = $derived(catalog.data ?? []);
  const rows = $derived(entries.filter(e => matches(query, [...catalogTexts(e), typeLabel(e.typeId)])));
  const extra = $derived(used.filter(u => !entries.some(e => inCatalog(e, u)) && matches(query, [u.name, u.partNo])));
  const lastUse = e => used.find(u => inCatalog(e, u));
  const oil = $derived(
    (overview.data?.visits ?? []).flatMap(v => v.items.map(i => ({ ...i, date: v.date }))).find(i => i.typeKey === 'oil_change' && i.oilSpec),
  );
  const codes = $derived([['Modellcode', car.modelCode], ['Motorcode', car.engineCode], ['FIN', car.vin]].filter(([, v]) => v));

  async function copy(label, value) {
    try {
      await copyText(value);
      note = `${label} kopiert.`;
    } catch (e) {
      note = e.message;
    }
  }

  const fromUsed = u => (dlg = { entry: null, preset: { name: u.name, oemNo: u.partNo, typeId: u.typeIds.length === 1 ? u.typeIds[0] : '' } });
</script>

<section class="card">
  <header>
    <h2>Teile &amp; Nummern</h2>
    <div class="row">
      {#if car.catalogUrl}<a class="btn" href={car.catalogUrl} target="_blank" rel="noopener">Originalkatalog öffnen</a>{/if}
      <button type="button" class="btn primary" onclick={() => (dlg = { entry: null, preset: {} })}>+ Teil anlegen</button>
    </div>
  </header>
  {#if codes.length}
    <div class="row" style="margin-bottom:10px">
      {#each codes as [label, value] (label)}
        <span class="code"><span class="small muted">{label}</span> <span class="num">{value}</span>
          <button type="button" class="btn small" aria-label="{label} kopieren" onclick={() => copy(label, value)}>Kopieren</button></span>
      {/each}
    </div>
    <p class="small muted" role="status" style="margin:0 0 8px">{note}</p>
  {:else}
    <p class="small muted">Trage unter „Fahrzeugdaten (FIN)“ FIN, Modell- und Motorcode ein, dann findest du Teile in Online-Katalogen leichter.</p>
  {/if}
  <label class="f" style="max-width:420px"><span>Suchen nach Bezeichnung oder Nummer</span><input type="search" placeholder="z. B. Ölfilter oder eine Teilenummer" bind:value={query}></label>
  {#if oil}
    <p style="margin:12px 0 0"><strong>Motoröl:</strong> {oil.oilSpec}{oil.oilLiters ? `, ${num(oil.oilLiters, 1)} L` : ''}{oil.oilNorm ? `, Freigabe ${oil.oilNorm}` : ''}
      <span class="muted small">(zuletzt {fdate(oil.date)})</span></p>
  {/if}
</section>

{#if catalog.error}<div class="errline">{catalog.error}</div>{/if}
{#if overview.error}<div class="errline">{overview.error}</div>{/if}

<section class="card">
  <header><h2>Mein Teilekatalog</h2></header>
  {#if !catalog.data}
    {#if !catalog.error}<p class="muted">Wird geladen …</p>{/if}
  {:else}
    {#each rows as e (e.id)}
      {@const u = lastUse(e)}
      <div class="part">
        <div class="info">
          <strong>{e.name}</strong>
          {#if e.typeId}<span class="small muted">{typeLabel(e.typeId)}</span>{/if}
          {#if e.oemNo}<span class="small">Original <span class="num">{e.oemNo}</span></span>{/if}
          {#each e.numbers as n}<span class="small">{n.brand} <span class="num">{n.number}</span></span>{/each}
          {#if e.notes}<span class="small muted">{e.notes}</span>{/if}
          {#if u}<span class="small muted">Zuletzt verbaut {fdate(u.date)}{u.priceCents != null ? `, ${eur(u.priceCents)}` : ''}</span>{/if}
        </div>
        <button type="button" class="btn small" aria-label="{e.name} bearbeiten" onclick={() => (dlg = { entry: e, preset: {} })}>Bearbeiten</button>
      </div>
    {:else}
      <div class="empty">{query ? 'Kein Teil im Katalog passt zur Suche.' : 'Noch keine Teile im Katalog. Lege z. B. den Ölfilter mit Originalnummer und Alternativen an.'}</div>
    {/each}
  {/if}
</section>

{#if catalog.data && extra.length}
  <section class="card">
    <header>
      <div>
        <h2>Aus deinen Einträgen</h2>
        <div class="small muted">Verbaute Teile, die noch nicht im Katalog stehen</div>
      </div>
    </header>
    {#each extra as u (u.key)}
      <div class="part">
        <div class="info">
          <strong>{u.name}</strong>
          {#if u.partNo}<span class="small num">{u.partNo}</span>{/if}
          <span class="small muted">{u.typeIds.map(typeLabel).join(', ')}</span>
          <span class="small muted">Zuletzt {fdate(u.date)}{u.priceCents != null ? `, ${eur(u.priceCents)}` : ''} · {u.count}×</span>
        </div>
        <button type="button" class="btn small" aria-label="{u.name} in den Katalog" onclick={() => fromUsed(u)}>In Katalog</button>
      </div>
    {/each}
  </section>
{/if}

<ShopCard {car} overview={overview.data} todos={todos.data} />

{#if dlg}
  <CatalogDialog {car} entry={dlg.entry} preset={dlg.preset} onsaved={quick.saved} onclose={() => (dlg = null)} />
{/if}

<style>
  .part { display: flex; gap: 10px; justify-content: space-between; align-items: center; padding: 8px 0; border-bottom: 1px solid var(--line); }
  .part:last-child { border-bottom: 0; }
  .info { display: flex; flex-direction: column; min-width: 0; overflow-wrap: anywhere; }
  .code { display: inline-flex; gap: 6px; align-items: center; flex-wrap: wrap; overflow-wrap: anywhere; }
</style>
