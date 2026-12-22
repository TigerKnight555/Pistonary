<script>
  import { eur, num, MI } from '../../lib/format.js';
  import { dist } from '../../lib/maint.js';
  import { hasYearData } from '../../lib/costs.js';

  let { years, error, unit } = $props();

  const COSTS = [
    ['Kraftstoff', 'fuelCents'], ['Wartung', 'maintenanceCents'], ['Ereignisse', 'eventsCents'],
    ['Sonstige', 'expensesCents'], ['Fixkosten', 'fixedCents'],
  ];
  const km = y => (y.distanceKm == null ? '–' : dist(y.distanceKm, unit));
  // L/100 km; bei Meilen-Tacho je 100 mi.
  const cons = y => (y.consumption == null ? '–' : num(unit === 'mi' ? y.consumption * MI : y.consumption, 2));
</script>

<section class="card">
  <header><h2>Jahresübersicht</h2><span class="small muted">Fixkosten anteilig ab dem ersten Eintrag bzw. Kauf</span></header>
  {#if error}<div class="errline">{error}</div>{/if}
  {#if !years}
    {#if !error}<p class="muted">Wird geladen …</p>{/if}
  {:else if !hasYearData(years)}
    <div class="empty">Noch keine Kosten erfasst.</div>
  {:else}
    <div class="only-wide tablewrap">
      <table>
        <thead>
          <tr>
            <th>Jahr</th><th class="n">Strecke</th><th class="n">Liter</th><th class="n">Ø L/100 {unit}</th>
            {#each COSTS as [label]}<th class="n">{label}</th>{/each}
            <th class="n">Gesamt</th>
          </tr>
        </thead>
        <tbody>
          {#each years as y (y.year)}
            <tr style="cursor:default">
              <td><strong>{y.year}</strong></td>
              <td class="n">{km(y)}</td>
              <td class="n">{num(y.liters, 1)}</td>
              <td class="n">{cons(y)}</td>
              {#each COSTS as [label, key] (label)}<td class="n">{eur(y[key])}</td>{/each}
              <td class="n"><strong>{eur(y.totalCents)}</strong></td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
    <div class="only-narrow swl">
      {#each years as y (y.year)}
        <div class="year">
          <div class="top"><strong>{y.year}</strong><span class="chip num">{eur(y.totalCents)}</span></div>
          <dl class="kv">
            {#each COSTS as [label, key] (label)}<dt>{label}</dt><dd>{eur(y[key])}</dd>{/each}
            <dt>Strecke</dt><dd>{km(y)}</dd>
            <dt>Liter</dt><dd>{num(y.liters, 1)}</dd>
            <dt>Ø L/100 {unit}</dt><dd>{cons(y)}</dd>
          </dl>
        </div>
      {/each}
    </div>
  {/if}
</section>

<style>
  .year { border: 1px solid var(--line); border-radius: var(--r); padding: 12px 14px; display: flex; flex-direction: column; gap: 6px; }
  .year .top { display: flex; justify-content: space-between; gap: 8px; align-items: center; }
  dl { margin: 0; }
</style>
