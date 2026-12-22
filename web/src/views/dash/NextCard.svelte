<script>
  import { go } from '../../lib/router.svelte.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { fdate } from '../../lib/format.js';
  import { dist, remainText, statusText } from '../../lib/maint.js';
  import { upcoming } from '../../lib/dashboard.js';

  let { car, overview, error, today } = $props();

  const unit = $derived(car.odoUnit === 'mi' ? 'mi' : 'km');
  const list = $derived(overview ? upcoming(overview.types) : []);
</script>

<section class="card">
  <header>
    <div>
      <h2>Als Nächstes fällig</h2>
      {#if overview}
        <div class="small muted">
          {overview.kmPerDay > 0
            ? `Bei deinem Schnitt von ${dist(overview.kmPerDay * 30.44, unit)} pro Monat`
            : 'Mit Tankungen über mindestens 30 Tage werden km-Fälligkeiten in Tage umgerechnet'}
        </div>
      {/if}
    </div>
  </header>
  {#if error}<div class="errline">{error}</div>{/if}
  {#if !overview}
    {#if !error}<p class="muted">Wird geladen …</p>{/if}
  {:else if list.length}
    <div class="next">
      {#each list as e (e.type.id)}
        <div>
          <span class="chip {e.status}"><span class="dot"></span>{statusText(e)}</span>
          <span>
            <strong>{e.type.label}</strong><br>
            <span class="small muted">
              {e.assumed === 'due' ? e.note : remainText(e, unit)}{e.forecastDate > today ? ` · ca. ${fdate(e.forecastDate)}` : ''}{e.type.key === 'tire_change' && e.note ? ` · ${e.note.split(',')[0]}` : ''}
            </span>
          </span>
          <button
            type="button" class="btn small {e.status === 'ok' ? '' : 'primary'}" aria-label="{e.type.label} erledigt"
            onclick={() => quick.open({ kind: 'visit', carId: car.id, preTypeId: e.type.id })}
          >Erledigt</button>
        </div>
      {/each}
    </div>
  {:else}
    <div class="empty">
      Noch keine Wartung mit Intervall erfasst.
      <button type="button" class="btn" onclick={() => go(`/wartung/${car.id}`)}>Zur Wartung</button>
    </div>
  {/if}
</section>
