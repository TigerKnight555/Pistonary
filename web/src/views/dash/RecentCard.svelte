<script>
  import { go } from '../../lib/router.svelte.js';
  import { num, eur, fdate } from '../../lib/format.js';
  import { dist } from '../../lib/maint.js';

  // refuelings: aufsteigend nach Datum (wie die API liefert)
  let { car, refuelings, error } = $props();

  const unit = $derived(car.odoUnit === 'mi' ? 'mi' : 'km');
  const last = $derived((refuelings ?? []).slice(-3).reverse());
</script>

<section class="card">
  <header>
    <h2>Letzte Tankungen</h2>
    <button type="button" class="btn small" onclick={() => go(`/tankbuch/${car.id}`)}>Alle anzeigen</button>
  </header>
  {#if error}<div class="errline">{error}</div>{/if}
  {#if !refuelings}
    {#if !error}<p class="muted">Wird geladen …</p>{/if}
  {:else if last.length}
    <div class="next">
      {#each last as r (r.id)}
        <div style="grid-template-columns:1fr auto">
          <div>
            <strong>{fdate(r.date)}</strong> <span class="muted small">{r.partial ? 'Teiltankung' : 'Volltankung'}</span>
            <div class="small muted num">{num(r.liters, 2)} L · {num(r.priceCents / 100 / r.liters, 3)} €/L · {dist(r.mileageKm, unit)}</div>
          </div>
          <span class="chip num">{eur(r.priceCents)}</span>
        </div>
      {/each}
    </div>
  {:else}
    <div class="empty">Noch keine Tankung erfasst.</div>
  {/if}
</section>
