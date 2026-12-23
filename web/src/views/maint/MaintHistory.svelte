<script>
  import { eur, fdate } from '../../lib/format.js';
  import { dist, filterVisits, itemLabel, performer } from '../../lib/maint.js';

  let { visits, entries, unit, typeId = $bindable(null), onedit } = $props();

  let query = $state('');
  let page = $state(0);
  let pageSize = $state(10);

  const types = $derived(entries.filter(e => e.count > 0 || e.type.id === typeId).map(e => e.type));
  const rows = $derived(filterVisits(visits, query, typeId));
  const pages = $derived(Math.max(1, Math.ceil(rows.length / pageSize)));
  const pg = $derived(Math.min(page, pages - 1));
  const slice = $derived(rows.slice(pg * pageSize, pg * pageSize + pageSize));
  const odo = v => (v.mileageKm == null ? '–' : dist(v.mileageKm, unit));
</script>

{#snippet images(v)}
  {#if v.attachments.length}<span class="chip">{v.attachments.length === 1 ? '1 Bild' : `${v.attachments.length} Bilder`}</span>{/if}
{/snippet}

<section class="card">
  <header><h2>Verlauf</h2><span class="small muted">{visits.length} insgesamt</span></header>
  <div class="fgrid" style="margin-bottom:12px">
    <label class="f"><span>Suche</span><input type="search" placeholder="Wartung, Werkstatt, Teil, Notiz" bind:value={query} oninput={() => (page = 0)}></label>
    <label class="f">
      <span>Art</span>
      <select value={typeId ?? ''} onchange={e => { typeId = Number(e.currentTarget.value) || null; page = 0; }}>
        <option value="">Alle</option>
        {#each types as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
      </select>
    </label>
  </div>

  {#if !rows.length}
    <div class="empty">{visits.length ? 'Kein Eintrag passt zum Filter.' : 'Noch keine Wartung erfasst.'}</div>
  {:else}
    <div class="only-wide tablewrap">
      <table>
        <thead><tr><th>Datum</th><th class="n">Tachostand</th><th>Wartungen</th><th>Gemacht von</th><th class="n">Gesamt</th></tr></thead>
        <tbody>
          {#each slice as v (v.id)}
            <tr onclick={() => onedit(v)}>
              <td><button type="button" class="link" onclick={e => { e.stopPropagation(); onedit(v); }}>{fdate(v.date)}</button></td>
              <td class="n">{odo(v)}</td>
              <td><span class="chips">{#each v.items as i (i.id)}<span class="chip">{itemLabel(i)}</span>{/each}{@render images(v)}</span></td>
              <td>{performer(v)}</td>
              <td class="n">{eur(v.totalCents)}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="only-narrow swl">
      {#each slice as v (v.id)}
        <button type="button" class="rcard" onclick={() => onedit(v)}>
          <span class="top"><strong>{fdate(v.date)}</strong><span class="chip num">{eur(v.totalCents)}</span></span>
          <span class="chips">{#each v.items as i (i.id)}<span class="chip">{itemLabel(i)}</span>{/each}{@render images(v)}</span>
          <span class="small muted num">{odo(v)} · {performer(v)}</span>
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
</section>

<style>
  .chips { display: flex; flex-wrap: wrap; gap: 4px; }
  .chips .chip { white-space: normal; }
  .link { border: 0; background: none; padding: 0; cursor: pointer; color: inherit; font: inherit; }
  .rcard {
    display: flex; flex-direction: column; gap: 6px; width: 100%; text-align: left; cursor: pointer;
    background: var(--surface); color: inherit; border: 1px solid var(--line); border-radius: var(--r); padding: 12px 14px;
  }
  .rcard:hover { border-color: var(--brand); }
  .rcard .top { display: flex; justify-content: space-between; gap: 8px; align-items: center; }
</style>
