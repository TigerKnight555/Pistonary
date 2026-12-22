<script>
  import { fdate } from '../../lib/format.js';
  import { STATUS_TXT, UNREC, SEASONS, dist, remainText, statusText, cardInterval, statusCounts, groupEntries } from '../../lib/maint.js';

  let { entries, unit, onnew, onhistory, ontypes } = $props();

  let filter = $state('');
  const tracked = $derived(entries.filter(e => e.tracked));
  const counts = $derived(statusCounts(tracked));
  const groups = $derived(groupEntries(tracked.filter(e => !filter || e.status === filter)));
</script>

{#if !tracked.length}
  <div class="empty">Noch keine Wartungsarten gewählt. <button class="btn" type="button" onclick={ontypes}>Arten auswählen</button></div>
{:else}
  <div class="row small">
    {#each Object.entries(STATUS_TXT) as [k, label]}
      <button type="button" class="chip {k}" class:active={filter === k} aria-pressed={filter === k} onclick={() => (filter = filter === k ? '' : k)}>
        {#if k !== 'none'}<span class="dot"></span>{/if}{label} ({counts[k]})
      </button>
    {/each}
  </div>
  {#if !groups.length}<div class="empty">Keine Wartung mit diesem Status.</div>{/if}
  <div class="mgroups">
    {#each groups as [group, list] (group)}
      <section>
        <h3 style="margin-bottom:8px">{group}</h3>
        <div class="mgrid">
          {#each list as e (e.type.id)}
            <!-- Klick auf die Karte nur als Maus-Komfort; Tastatur nutzt den Titel-Knopf. -->
            <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
            <div
              class="mcard" class:none={e.status === 'none' && !e.count} style={e.assumed ? 'border-style:dashed' : ''}
              onclick={() => onnew(e.type.id)}
            >
              <div class="row" style="justify-content:space-between">
                <button type="button" class="title" onclick={ev => { ev.stopPropagation(); onnew(e.type.id); }}>{e.type.label}</button>
                <span class="chip {e.status}">{#if e.status !== 'none'}<span class="dot"></span>{/if}{statusText(e)}</span>
              </div>
              <span class="chip wrapchip">{cardInterval(e, unit)}</span>
              {#if e.assumed}<span class="chip wrapchip">Angenommen: {UNREC[e.assumed]}</span>{/if}
              <div class="remain {e.status}">
                {remainText(e, unit)}
                {#if e.note && (e.remainingDays != null || e.remainingKm != null)}<div class="small" style="font-weight:400">{e.note}</div>{/if}
              </div>
              {#if e.last}
                <dl class="kv">
                  <dt>Zuletzt</dt><dd>{fdate(e.last.date)}</dd>
                  {#if e.last.mileageKm != null}<dt>Bei</dt><dd>{dist(e.last.mileageKm, unit)}</dd>{/if}
                  {#if e.dueDate}<dt>Fällig am</dt><dd>{fdate(e.dueDate)}</dd>{/if}
                  {#if e.dueKm != null}<dt>Fällig bei</dt><dd>{dist(e.dueKm, unit)}</dd>{/if}
                  {#if e.last.tireSeason}<dt>Montiert</dt><dd>{SEASONS[e.last.tireSeason]}</dd>{/if}
                </dl>
                <div class="acts">
                  <button type="button" class="btn ghost" onclick={ev => { ev.stopPropagation(); onhistory(e.type.id); }}>Verlauf ({e.count})</button>
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </section>
    {/each}
  </div>
{/if}

<style>
  button.chip { cursor: pointer; font-family: inherit; }
  button.title { background: none; border: 0; padding: 0; font: inherit; font-weight: 700; color: inherit; cursor: pointer; text-align: left; }
  button.chip.active { outline: 2px solid currentColor; }
  .wrapchip { align-self: flex-start; white-space: normal; }
</style>
