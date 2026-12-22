<script>
  import { eur } from '../../lib/format.js';
  import { PERIODS, perDistanceText } from '../../lib/dashboard.js';
  import CostBreakdown from '../../components/CostBreakdown.svelte';

  let { car, costs, error, months = $bindable() } = $props();

  let open = $state(false);
  const perDistance = $derived(perDistanceText(costs?.per100KmCents, car.odoUnit));
</script>

<details class="card wid" bind:open>
  <summary>
    <div>
      <div class="label">Gesamtkosten · {PERIODS[months]}</div>
      <h3 class="num" style="font-size:1.5rem">{costs ? eur(costs.totalCents) : '–'}</h3>
      {#if costs}
        <div class="small muted">Ø {eur(costs.perMonthCents)} pro Monat{perDistance ? ` · ${perDistance} (Sprit, Wartung und Ereignisse von der ersten bis zur letzten Tankung)` : ''}</div>
      {/if}
    </div>
    <span class="chev" aria-hidden="true">▾</span>
  </summary>
  <div style="margin-top:12px">
    <CostBreakdown {costs} {error} bind:months />
    <p style="margin:10px 0 0"><a class="btn" href="#/kosten/{car.id}">Alle Kosten ansehen</a></p>
  </div>
</details>
<!-- Ein geschlossenes Widget zeigt Ladefehler sonst nicht an. -->
{#if error && !open}<div class="errline">{error}</div>{/if}
