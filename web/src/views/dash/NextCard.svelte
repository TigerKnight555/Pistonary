<script>
  import { go } from '../../lib/router.svelte.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { fdate } from '../../lib/format.js';
  import { dist, maintSections, remainText, statusText } from '../../lib/maint.js';
  import { brief, upcoming } from '../../lib/dashboard.js';

  let { car, overview, error, today } = $props();

  const unit = $derived(car.odoUnit === 'mi' ? 'mi' : 'km');
  const list = $derived(overview ? upcoming(overview.types, Infinity) : []);
  const open = $derived(overview ? maintSections(overview.types).open.length : 0); // gewählt, aber nie eingetragen
  let all = $state(false);
  const shown = $derived(all ? list : brief(list));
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
      {#each shown as e (e.type.id)}
        <div class:calm={e.status === 'ok'}>
          {#if e.status === 'ok'}<span class="dot"></span>{:else}<span class="chip {e.status}"><span class="dot"></span>{statusText(e)}</span>{/if}
          <span>
            <strong>{e.type.label}</strong><br>
            <span class="small muted">
              {e.assumed === 'due' ? e.note : remainText(e, unit)}{e.forecastDate > today ? ` · ${e.forecastDate === e.dueDate ? 'am' : 'ca.'} ${fdate(e.forecastDate)}` : ''}{e.type.key === 'tire_change' && e.note ? ` · ${e.note.split(',')[0]}` : ''}
            </span>
          </span>
          {#if e.status !== 'ok'}<button
            type="button" class="btn small primary" aria-label="{e.type.label} erledigt"
            onclick={() => quick.open({ kind: 'visit', carId: car.id, preTypeId: e.type.id })}
          >Erledigt</button>{/if}
        </div>
      {/each}
    </div>
    {#if list.length > brief(list).length}
      <button type="button" class="linkbtn" onclick={() => (all = !all)}>{all ? 'Weniger anzeigen' : `Alle ${list.length} anzeigen`}</button>
    {/if}
  {:else}
    <div class="empty">
      {overview.types.some(e => e.tracked) ? 'Zu den ausgewählten Wartungsarten steht nichts an.' : 'Keine Wartungsarten ausgewählt.'}
      <button type="button" class="btn" onclick={() => go(`/wartung/${car.id}`)}>Zur Wartung</button>
    </div>
  {/if}
  {#if open}
    <button type="button" class="linkbtn" style="display:block" onclick={() => go(`/wartung/${car.id}`)}>{open === 1 ? '1 Art' : `${open} Arten`} noch ohne Eintrag</button>
  {/if}
</section>
