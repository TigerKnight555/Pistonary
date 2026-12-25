<script>
  // Alles außer Tanken, Wartung und Fixkosten (mergeEntries).
  import Filter from '../../components/Filter.svelte';
  import Pager from '../../components/Pager.svelte';
  import { eur, fdate } from '../../lib/format.js';
  import { dist } from '../../lib/maint.js';
  import { filterEntries, groups, sortEntries, sumCents, validFilter } from '../../lib/costs.js';

  let { items, error, unit, onnew, onedit } = $props();

  let query = $state('');
  let filter = $state('all'); // 'all' oder 'v:<Kategorie>'
  let sortKey = $state('date');
  let sortDir = $state(-1);
  let page = $state(0);
  let pageSize = $state(10);

  const options = $derived(groups(items ?? []).map(g => [g, g]));
  const value = $derived(filter === 'all' ? null : filter.slice(2));
  // Die gewählte Kategorie kann durch Ändern oder Löschen verschwinden.
  $effect.pre(() => {
    if (items) filter = validFilter(filter, options);
  });
  const rows = $derived(sortEntries(filterEntries(items ?? [], query, value), sortKey, sortDir));
  const pages = $derived(Math.max(1, Math.ceil(rows.length / pageSize)));
  const pg = $derived(Math.min(page, pages - 1));
  const slice = $derived(rows.slice(pg * pageSize, pg * pageSize + pageSize));
  const filtering = $derived(!!query.trim() || filter !== 'all');

  const money = e => (e.cents == null ? '–' : eur(e.cents));

  function sortBy(k) {
    if (sortKey === k) sortDir = -sortDir;
    else {
      sortKey = k;
      sortDir = -1;
    }
    page = 0;
  }
  const arrow = k => (sortKey === k ? (sortDir > 0 ? ' ▲' : ' ▼') : '');
</script>

<section class="card">
  <header>
    <div>
      <div class="label">Andere Kosten{filtering ? ' (Auswahl)' : ''}</div>
      <h3 class="num">{items ? eur(sumCents(rows)) : '–'}</h3>
    </div>
    <button type="button" class="btn primary" onclick={onnew}>+ Kosten</button>
  </header>
  {#if error}<div class="errline">{error}</div>{/if}
  {#if !items}
    {#if !error}<p class="muted">Wird geladen …</p>{/if}
  {:else if !items.length}
    <div class="empty">Noch nichts erfasst. Hierher gehören Zubehör, Parken, Umbauten oder Schäden. Reparaturen stehen unter Wartung.</div>
  {:else}
    <Filter active={(query.trim() ? 1 : 0) + (filter !== 'all' ? 1 : 0)} onreset={() => { query = ''; filter = 'all'; page = 0; }}>
      <label class="f"><span>Suche</span><input type="search" bind:value={query} oninput={() => (page = 0)}></label>
      <label class="f">
        <span>Kategorie</span>
        <select bind:value={filter} onchange={() => (page = 0)}>
          <option value="all">Alle</option>
          {#each options as [v, l] (v)}<option value="v:{v}">{l}</option>{/each}
        </select>
      </label>
      <label class="f only-narrow">
        <span>Sortierung</span>
        <select value="{sortKey}:{sortDir}" onchange={e => { const [k, d] = e.currentTarget.value.split(':'); sortKey = k; sortDir = Number(d); page = 0; }}>
          <option value="date:-1">Neueste zuerst</option>
          <option value="date:1">Älteste zuerst</option>
          <option value="amount:-1">Höchster Betrag zuerst</option>
          <option value="amount:1">Niedrigster Betrag zuerst</option>
        </select>
      </label>
    </Filter>

    {#if !rows.length}
      <div class="empty">Kein Eintrag passt zum Filter.</div>
    {:else}
      <div class="only-wide tablewrap">
        <table>
          <thead>
            <tr>
              <th><button type="button" onclick={() => sortBy('date')}>Datum{arrow('date')}</button></th>
              <th>Titel</th>
              <th>Kategorie</th>
              <th class="n">Tachostand</th>
              <th class="n"><button type="button" onclick={() => sortBy('amount')}>Kosten{arrow('amount')}</button></th>
            </tr>
          </thead>
          <tbody>
            {#each slice as e (e.kind + e.id)}
              <tr onclick={() => onedit(e.item)}>
                <td><button type="button" class="link" onclick={ev => { ev.stopPropagation(); onedit(e.item); }}>{fdate(e.date)}</button></td>
                <td>{e.title}{#if e.description}<div class="small muted">{e.description}</div>{/if}</td>
                <td><span class="chip">{e.group}</span></td>
                <td class="n">{e.mileageKm == null ? '–' : dist(e.mileageKm, unit)}</td>
                <td class="n">{money(e)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="only-narrow swl">
        {#each slice as e (e.kind + e.id)}
          <button type="button" class="rcard" onclick={() => onedit(e.item)}>
            <span class="top"><strong>{e.title}</strong><span class="chip num">{money(e)}</span></span>
            <span class="small muted num">
              {fdate(e.date)} · {e.group}{e.mileageKm != null ? ` · ${dist(e.mileageKm, unit)}` : ''}
            </span>
          </button>
        {/each}
        <div class="hint">Antippen zum Bearbeiten</div>
      </div>
      <Pager count={rows.length} bind:page bind:pageSize />
    {/if}
  {/if}
</section>

<style>
  .link { border: 0; background: none; padding: 0; cursor: pointer; color: inherit; font: inherit; }
  .rcard {
    display: flex; flex-direction: column; gap: 6px; width: 100%; text-align: left; cursor: pointer;
    background: var(--surface); color: inherit; border: 1px solid var(--line); border-radius: var(--r); padding: 12px 14px;
  }
  .rcard:hover { border-color: var(--brand); }
  .rcard .top { display: flex; justify-content: space-between; gap: 8px; align-items: center; }
  /* label.f (flex) würde .only-narrow sonst überstimmen. */
  @media (min-width: 761px) { label.only-narrow { display: none; } }
</style>
