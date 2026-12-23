<script>
  import { api } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { resource } from '../../lib/resource.svelte.js';
  import { eur, fdate } from '../../lib/format.js';
  import { chartPoints, valueSummary } from '../../lib/garage.js';
  import ValuationDialog from './ValuationDialog.svelte';

  let { car } = $props();

  const valuations = resource(() => `/api/cars/${car.id}/valuations`);
  const costs = resource(() => `/api/cars/${car.id}/costs/since-purchase`);
  let dlg = $state(null); // null | { item }
  let error = $state('');

  const sum = $derived(valueSummary(car.purchasePriceCents, costs.data?.totalCents ?? null, valuations.data ?? []));
  const chart = $derived(chartPoints(valuations.data ?? [], 600, 180));
  const signed = c => (c > 0 ? '+' : '') + eur(c);

  async function remove(v) {
    if (!confirm(`Den Wert vom ${fdate(v.date)} löschen?`)) return;
    error = '';
    try {
      await api.del(`/api/valuations/${v.id}`);
      quick.saved();
    } catch (e) {
      error = e.message;
    }
  }
</script>

<section class="card">
  <header>
    <div>
      <h2>Was kostet mich das Auto?</h2>
      <div class="small muted">{car.purchaseDate ? `Seit dem Kauf am ${fdate(car.purchaseDate)}` : 'Alle erfassten Kosten (kein Kaufdatum eingetragen)'}</div>
    </div>
  </header>
  {#if costs.error}<div class="errline">{costs.error}</div>{/if}
  <dl class="kv" style="max-width:480px;font-size:.95rem">
    <dt>Kaufpreis</dt><dd>{car.purchasePriceCents == null ? '–' : eur(car.purchasePriceCents)}</dd>
    <dt>Kosten seit dem Kauf</dt><dd>{costs.data ? eur(costs.data.totalCents) : '–'}</dd>
    <dt>Letzter erfasster Wert</dt><dd>{sum.latest ? `${eur(sum.latest.valueCents)} (${fdate(sum.latest.date)})` : '–'}</dd>
    {#if sum.changeCents != null}<dt>Wert gegenüber Kaufpreis</dt><dd>{signed(sum.changeCents)}</dd>{/if}
    {#if sum.netCents != null}<dt>Kaufpreis + Kosten − Wert</dt><dd><strong>{eur(sum.netCents)}</strong></dd>{/if}
  </dl>
  {#if car.purchasePriceCents == null}
    <p class="small muted" style="margin-bottom:0">Den Kaufpreis trägst du unter <a href="#/cars/{car.id}">Details</a> ein.</p>
  {/if}
</section>

<section class="card">
  <header>
    <div>
      <h2>Wertentwicklung</h2>
      <div class="small muted">Gutachten oder eigene Schätzungen, z. B. für die Oldtimer-Versicherung</div>
    </div>
    <button type="button" class="btn primary" onclick={() => (dlg = { item: null })}>+ Wert erfassen</button>
  </header>
  {#if valuations.error}<div class="errline">{valuations.error}</div>{/if}
  <div class="errline" role="alert">{error}</div>
  {#if chart}
    <div class="chart">
      <svg viewBox="0 0 600 180" role="img" aria-label="Wertverlauf von {fdate(chart.from)} bis {fdate(chart.to)}">
        <polyline points={chart.points.map(p => `${p.x},${p.y}`).join(' ')} fill="none" stroke="var(--brand)" stroke-width="2" />
        {#each chart.points as p (p.id)}
          <circle cx={p.x} cy={p.y} r="4" fill="var(--brand)"><title>{fdate(p.date)}: {eur(p.valueCents)}</title></circle>
        {/each}
      </svg>
      <div class="row small muted" style="justify-content:space-between"><span>{fdate(chart.from)}</span><span>{fdate(chart.to)}</span></div>
      <div class="small muted">zwischen {eur(chart.lo)} und {eur(chart.hi)}</div>
    </div>
  {/if}
  {#if !valuations.data}
    {#if !valuations.error}<p class="muted">Wird geladen …</p>{/if}
  {:else}
    <div>
      {#each valuations.data as v (v.id)}
        <div class="row val">
          <div>
            <strong class="num">{eur(v.valueCents)}</strong> <span class="small muted num">{fdate(v.date)}</span>
            {#if v.source}<div class="small muted">{v.source}</div>{/if}
          </div>
          <span class="row" style="gap:6px;flex-wrap:nowrap">
            <button type="button" class="btn small" onclick={() => (dlg = { item: v })}>Bearbeiten</button>
            <button type="button" class="icon-btn" aria-label="Wert vom {fdate(v.date)} löschen" onclick={() => remove(v)}>✕</button>
          </span>
        </div>
      {:else}
        <p class="muted">Noch kein Wert erfasst.</p>
      {/each}
    </div>
  {/if}
</section>

{#if dlg}
  <ValuationDialog {car} item={dlg.item} onclose={() => (dlg = null)} />
{/if}

<style>
  .val { justify-content: space-between; gap: 8px; padding: 8px 0; border-bottom: 1px solid var(--line); }
  .val > div { min-width: 0; overflow-wrap: anywhere; }
</style>
