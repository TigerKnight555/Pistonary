<script>
  // Liste der Ereignisse (kind 'event') oder sonstigen Kosten ('expense').
  import { eur, fdate } from '../../lib/format.js';
  import { dist } from '../../lib/maint.js';
  import { EVENT_TYPES, categories, filterEvents, filterExpenses, sortEntries, sumCents, validFilter } from '../../lib/costs.js';

  let { kind, items, error, unit, onnew, onedit } = $props();

  const isEvent = $derived(kind === 'event');
  const title = $derived(isEvent ? 'Ereignisse' : 'Sonstige Kosten');

  let query = $state('');
  let filter = $state('all'); // 'all' oder 'v:<Typ bzw. Kategorie>'
  let sortKey = $state('date');
  let sortDir = $state(-1);
  let page = $state(0);
  let pageSize = $state(10);

  const options = $derived(
    isEvent
      ? Object.entries(EVENT_TYPES)
      : [...categories(items ?? []), ...((items ?? []).some(e => !e.category) ? [''] : [])].map(c => [c, c || 'Ohne Kategorie']),
  );
  const value = $derived(filter === 'all' ? null : filter.slice(2));
  // Die gewählte Kategorie kann durch Ändern oder Löschen verschwinden.
  $effect.pre(() => {
    if (items) filter = validFilter(filter, options);
  });
  const rows = $derived(
    sortEntries(isEvent ? filterEvents(items ?? [], query, value) : filterExpenses(items ?? [], query, value), sortKey, sortDir),
  );
  const pages = $derived(Math.max(1, Math.ceil(rows.length / pageSize)));
  const pg = $derived(Math.min(page, pages - 1));
  const slice = $derived(rows.slice(pg * pageSize, pg * pageSize + pageSize));
  const filtering = $derived(!!query.trim() || filter !== 'all');

  const name = e => (isEvent ? e.title : e.description);
  const group = e => (isEvent ? (EVENT_TYPES[e.type] ?? e.type) : e.category);
  const cents = e => (isEvent ? e.costCents : e.amountCents);
  const money = e => (cents(e) == null ? '–' : eur(cents(e)));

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
      <div class="label">Summe {title}{filtering ? ' (Auswahl)' : ''}</div>
      <h3 class="num">{items ? eur(sumCents(rows)) : '–'}</h3>
    </div>
    <button type="button" class="btn primary" onclick={onnew}>{isEvent ? '+ Ereignis' : '+ Sonstige Kosten'}</button>
  </header>
  {#if error}<div class="errline">{error}</div>{/if}
  {#if !items}
    {#if !error}<p class="muted">Wird geladen …</p>{/if}
  {:else if !items.length}
    <div class="empty">{isEvent ? 'Noch keine Ereignisse erfasst.' : 'Noch keine sonstigen Kosten erfasst.'}</div>
  {:else}
    <div class="fgrid" style="margin-bottom:12px">
      <label class="f"><span>Suche</span><input type="search" bind:value={query} oninput={() => (page = 0)}></label>
      <label class="f">
        <span>{isEvent ? 'Typ' : 'Kategorie'}</span>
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
    </div>

    {#if !rows.length}
      <div class="empty">Kein Eintrag passt zum Filter.</div>
    {:else}
      <div class="only-wide tablewrap">
        <table>
          <thead>
            <tr>
              <th><button type="button" onclick={() => sortBy('date')}>Datum{arrow('date')}</button></th>
              <th>{isEvent ? 'Titel' : 'Beschreibung'}</th>
              <th>{isEvent ? 'Typ' : 'Kategorie'}</th>
              {#if isEvent}<th class="n">Tachostand</th>{/if}
              <th class="n"><button type="button" onclick={() => sortBy('amount')}>{isEvent ? 'Kosten' : 'Betrag'}{arrow('amount')}</button></th>
            </tr>
          </thead>
          <tbody>
            {#each slice as e (e.id)}
              <tr onclick={() => onedit(e)}>
                <td><button type="button" class="link" onclick={ev => { ev.stopPropagation(); onedit(e); }}>{fdate(e.date)}</button></td>
                <td>{name(e)}{#if isEvent && e.description}<div class="small muted">{e.description}</div>{/if}</td>
                <td>{#if group(e)}<span class="chip">{group(e)}</span>{:else}–{/if}</td>
                {#if isEvent}<td class="n">{e.mileageKm == null ? '–' : dist(e.mileageKm, unit)}</td>{/if}
                <td class="n">{money(e)}</td>
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
      <div class="only-narrow swl">
        {#each slice as e (e.id)}
          <button type="button" class="rcard" onclick={() => onedit(e)}>
            <span class="top"><strong>{name(e)}</strong><span class="chip num">{money(e)}</span></span>
            <span class="small muted num">
              {fdate(e.date)}{group(e) ? ` · ${group(e)}` : ''}{isEvent && e.mileageKm != null ? ` · ${dist(e.mileageKm, unit)}` : ''}
            </span>
          </button>
        {/each}
        <div class="hint">Antippen zum Bearbeiten</div>
      </div>
      <div class="pager">
        <span class="muted">{pg * pageSize + 1}–{Math.min(rows.length, pg * pageSize + pageSize)} von {rows.length}</span>
        <div class="row">
          <select aria-label="Einträge pro Seite" style="width:auto" bind:value={pageSize} onchange={() => (page = 0)}>
            {#each [10, 25, 50] as n}<option value={n}>{n}</option>{/each}
          </select>
          <button type="button" class="btn" disabled={pg <= 0} onclick={() => (page = pg - 1)}>Zurück</button>
          <button type="button" class="btn" disabled={pg >= pages - 1} onclick={() => (page = pg + 1)}>Weiter</button>
        </div>
      </div>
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
