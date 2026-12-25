<script>
  // Zeitraumwahl und Kostenverteilung (Dashboard-Karte und Kostenseite).
  import { eur, num } from '../lib/format.js';
  import { PERIODS, costParts } from '../lib/dashboard.js';

  let { costs, error, months = $bindable() } = $props();

  const parts = $derived(costs ? costParts(costs) : []);
</script>

<label class="f" style="max-width:220px">
  <span>Zeitraum</span>
  <select value={months} onchange={e => (months = Number(e.currentTarget.value))}>
    {#each Object.entries(PERIODS) as [v, l]}<option value={Number(v)}>{l}</option>{/each}
  </select>
</label>
{#if error}<div class="errline">{error}</div>{/if}
{#if !costs}
  {#if !error}<p class="muted">Wird geladen …</p>{/if}
{:else}
  {#if parts.length}
    <div class="bars" role="img" aria-label="Kostenverteilung">
      {#each parts as p (p.label)}<span style="width:{p.share}%;background:{p.color}"></span>{/each}
    </div>
    <div class="legend">
      {#each parts as p (p.label)}
        <span><i class="sw" style="background:{p.color}"></i>{p.label}</span>
        <span class="num">{eur(p.cents)}</span>
        <span class="num muted small">{num(p.share)} % · Ø {eur(p.perMonthCents)}/Mon.</span>
      {/each}
    </div>
  {:else}
    <p class="muted">Keine Kosten in diesem Zeitraum.</p>
  {/if}
  <p class="small muted" style="margin-top:8px">
    Berechnet über {costs.months} {costs.months === 1 ? 'Monat' : 'Monate'}. Fixkosten werden anteilig pro Monat gerechnet.
    {#if costs.per100KmCents != null}Die Kosten je Strecke umfassen Sprit, Wartung, Umbauten und Schäden von der ersten bis zur letzten Tankung, ohne Ausgaben wie Zubehör oder Parken.{/if}
  </p>
{/if}
