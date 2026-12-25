<script>
  // Fahrzeugmappe: alles Wichtige zu einem Fahrzeug, gedacht zum Drucken oder als PDF.
  import { carImageUrl } from '../lib/image.js';
  import { upcoming } from '../lib/dashboard.js';
  import { eur, fdate, num } from '../lib/format.js';
  import { EQUIPMENT_STATES, TIRE_SEASONS } from '../lib/garage.js';
  import { dist } from '../lib/maint.js';
  import { DEFAULTS, history, historyCents, vehicleFacts } from '../lib/mappe.js';
  import { resource } from '../lib/resource.svelte.js';
  import { go } from '../lib/router.svelte.js';
  import PageHead from '../components/PageHead.svelte';

  let { id } = $props();

  const of = path => resource(() => `/api/cars/${id}${path}`);
  const car = of('');
  const overview = of('/maintenance');
  const events = of('/events');
  const tires = of('/tires');
  const equipment = of('/equipment');
  const parts = [car, overview, events, tires, equipment];
  // Eine Mappe mit stillschweigend fehlenden Teilen wäre schlimmer als keine.
  const error = $derived(parts.map(p => p.error).find(Boolean) ?? '');
  const ready = $derived(!error && parts.every(p => p.data));

  let show = $state({ ...DEFAULTS });
  const c = $derived(car.data);
  const name = $derived(c ? `${c.manufacturer} ${c.model}` : '');
  const rows = $derived(ready ? history(overview.data.visits, events.data) : []);
  const next = $derived(ready ? upcoming(overview.data.types, Infinity) : []);
  const today = new Date().toLocaleDateString('sv-SE');
  const km = v => dist(v, c.odoUnit);

  // Der Seitentitel wird der Dateiname des PDF.
  $effect(() => {
    if (!name) return;
    const before = document.title;
    document.title = `Fahrzeugmappe ${name}`;
    return () => (document.title = before);
  });
</script>

<div class="noprint stack">
  <PageHead title="Fahrzeugmappe" sub={name}>
    <button type="button" class="btn" onclick={() => go(`/cars/${id}`)}>Zurück</button>
    <button type="button" class="btn primary" onclick={() => window.print()} disabled={!ready}>Drucken / PDF</button>
  </PageHead>
  <section class="card">
    <div class="label" style="margin-bottom:8px">Was soll hinein?</div>
    <div class="opts">
      <label class="check"><input type="checkbox" bind:checked={show.ids}>Kennzeichen und FIN</label>
      <label class="check"><input type="checkbox" bind:checked={show.due}>Nächste Fälligkeiten</label>
      <label class="check"><input type="checkbox" bind:checked={show.costs}>Kosten</label>
      <label class="check"><input type="checkbox" bind:checked={show.notes}>Notizen</label>
    </div>
    <p class="small muted" style="margin:10px 0 0">Für ein PDF im Druckfenster „Als PDF speichern“ wählen. Am iPhone die Vorschau im Druckfenster antippen und dann teilen.</p>
  </section>
  {#if error}<div class="errline">{error}</div>{:else if !ready}<p class="muted">Wird geladen …</p>{/if}
</div>

{#if ready}
  <article class="card doc">
    <div class="top">
      <div>
        <h1>{name}</h1>
        <div class="muted">Stand {fdate(today)}{overview.data.currentMileageKm ? ` · ${km(overview.data.currentMileageKm)}` : ''}</div>
      </div>
      {#if c.imageVersion}<img src={carImageUrl(c)} alt="">{/if}
    </div>

    <section>
      <h2>Fahrzeugdaten</h2>
      <dl class="kv">
        {#each vehicleFacts(c, show) as [k, v] (k)}<dt>{k}</dt><dd>{v}</dd>{/each}
      </dl>
      {#if show.notes && c.notes}<p class="pre">{c.notes}</p>{/if}
    </section>

    {#if show.due && next.length}
      <section>
        <h2>Nächste Fälligkeiten</h2>
        <dl class="kv">
          {#each next as e (e.type.id)}
            <dt>{e.type.label}</dt>
            <dd>{[e.dueDate && fdate(e.dueDate), e.dueKm != null && `bei ${km(e.dueKm)}`].filter(Boolean).join(' oder ') || e.note}</dd>
          {/each}
        </dl>
      </section>
    {/if}

    <section>
      <h2>Wartungen, Reparaturen und Umbauten</h2>
      {#each rows as r (r.key)}
        <div class="entry" class:money={show.costs}>
          <div class="num"><strong>{fdate(r.date)}</strong>{#if r.mileageKm != null}<div class="small muted">{km(r.mileageKm)}</div>{/if}</div>
          <div>
            {#each r.works as w}<div><strong>{w.label}</strong>{#if w.detail}<span class="muted">{' · '}{w.detail}</span>{/if}</div>{/each}
            {#if r.parts}<div class="small">Teile: {r.parts}</div>{/if}
            {#if r.by}<div class="small muted">{r.by}</div>{/if}
            {#if show.notes && r.notes}<div class="small pre">{r.notes}</div>{/if}
          </div>
          {#if show.costs}<div class="num cost">{r.cents == null ? '–' : eur(r.cents)}</div>{/if}
        </div>
      {:else}
        <p class="muted">Noch keine Einträge.</p>
      {/each}
      {#if show.costs && rows.length}<div class="sum"><span>Summe</span><span class="num">{eur(historyCents(rows))}</span></div>{/if}
    </section>

    {#if tires.data.sets.length}
      <section>
        <h2>Reifen</h2>
        {#each tires.data.sets as t (t.id)}
          <div class="line">
            <strong>{t.name}</strong> ({TIRE_SEASONS[t.season]}{t.mounted ? ', montiert' : ''})
            <div class="small muted">{[t.brand, t.size, t.dot && `DOT ${t.dot}`, t.treadMm != null && `Profil ${num(t.treadMm, 1)} mm`, `${t.kmIncomplete ? 'mind. ' : ''}${km(t.km)} gefahren`].filter(Boolean).join(' · ')}</div>
          </div>
        {/each}
      </section>
    {/if}

    {#if equipment.data.some(e => e.state !== 'removed')}
      <section>
        <h2>Ausstattung</h2>
        <p style="margin:0">{equipment.data.filter(e => e.state !== 'removed').map(e => (e.state === 'original' ? e.name : `${e.name} (${EQUIPMENT_STATES[e.state] ?? e.state})`)).join(', ')}</p>
      </section>
    {/if}
    <div class="small muted foot">Erstellt mit Pistonary am {fdate(today)} aus selbst erfassten Angaben.</div>
  </article>
{/if}

<style>
  .stack { display: flex; flex-direction: column; gap: 18px; }
  .opts { display: flex; flex-wrap: wrap; gap: 8px 22px; }
  .doc { display: flex; flex-direction: column; gap: 22px; }
  .doc h2 { margin-bottom: 8px; padding-bottom: 4px; border-bottom: 2px solid var(--line); break-after: avoid; }
  .top { display: flex; justify-content: space-between; align-items: flex-start; gap: 16px; }
  .top img { width: min(38%, 220px); max-height: 150px; object-fit: cover; border-radius: 8px; }
  .kv { max-width: 560px; }
  .entry { display: grid; grid-template-columns: 96px 1fr; gap: 12px; padding: 8px 0; border-bottom: 1px solid var(--line); break-inside: avoid; }
  .entry.money { grid-template-columns: 96px 1fr auto; }
  .entry > div { min-width: 0; overflow-wrap: anywhere; }
  .cost { white-space: nowrap; }
  .sum { display: flex; justify-content: space-between; padding-top: 8px; font-weight: 700; }
  .line { padding: 5px 0; break-inside: avoid; }
  .pre { white-space: pre-wrap; margin: 6px 0 0; }
  .foot { break-inside: avoid; }
</style>
