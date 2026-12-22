<script>
  import { eur, num, MI } from '../../lib/format.js';
  import { PERIODS, costParts } from '../../lib/dashboard.js';

  let { car, costs, error, months = $bindable() } = $props();

  let open = $state(false);
  const parts = $derived(costs ? costParts(costs) : []);
  const perDistance = $derived(
    costs?.perKmCents == null ? ''
      : car.odoUnit === 'mi' ? `${num(costs.perKmCents * MI)} ct je mi` : `${num(costs.perKmCents)} ct je km`,
  );
</script>

<details class="card wid" bind:open>
  <summary>
    <div>
      <div class="label">Gesamtkosten · {PERIODS[months]}</div>
      <h3 class="num" style="font-size:1.5rem">{costs ? eur(costs.totalCents) : '–'}</h3>
      {#if costs}
        <div class="small muted">Ø {eur(costs.perMonthCents)} pro Monat{perDistance ? ` · ${perDistance} (ohne Fixkosten)` : ''}</div>
      {/if}
    </div>
    <span class="chev" aria-hidden="true">▾</span>
  </summary>
  <div style="margin-top:12px">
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
      </p>
    {/if}
  </div>
</details>
<!-- Ein geschlossenes Widget zeigt Ladefehler sonst nicht an. -->
{#if error && !open}<div class="errline">{error}</div>{/if}
