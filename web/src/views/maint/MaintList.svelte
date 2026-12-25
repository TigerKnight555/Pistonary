<script>
  import { fdate } from '../../lib/format.js';
  import { UNREC, SEASONS, dist, remainText, statusText, cardInterval, maintSections } from '../../lib/maint.js';

  import { go } from '../../lib/router.svelte.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { todoChip } from '../../lib/dashboard.js';
  import { session } from '../../lib/session.svelte.js';

  let { car, todos, tires, entries, unit, onnew, onhistory, ontypes } = $props();

  const s = $derived(maintSections(entries));
  const today = new Date().toLocaleDateString('sv-SE');
  const warnings = $derived(tires.flatMap(t => t.warnings.map(w => ({ ...w, name: t.name }))));
  const pending = $derived(s.due.length + todos.length + warnings.length > 0);
</script>

{#snippet item(e)}
  <details class="mrow">
    <summary>
      <span class="dot {e.status}"></span>
      <span class="txt">
        <strong>{e.type.label}</strong>
        <span class="small muted">{e.status === 'none' && !e.count ? cardInterval(e, unit) : remainText(e, unit)}{e.assumed ? ' · angenommen' : ''}</span>
      </span>
      {#if e.status === 'overdue' || e.status === 'soon'}<span class="chip {e.status}">{statusText(e)}</span>{/if}
      <span class="chev" aria-hidden="true">▾</span>
    </summary>
    <div class="more">
      {#if e.note && (e.remainingDays != null || e.remainingKm != null)}<div class="small">{e.note}</div>{/if}
      <dl class="kv">
        {#if e.last}
          <dt>Zuletzt</dt><dd>{fdate(e.last.date)}{e.last.mileageKm != null ? ` bei ${dist(e.last.mileageKm, unit)}` : ''}</dd>
          {#if e.last.tireSeason}<dt>Montiert</dt><dd>{SEASONS[e.last.tireSeason]}</dd>{/if}
        {/if}
        {#if e.dueDate}<dt>Fällig am</dt><dd>{fdate(e.dueDate)}</dd>{/if}
        {#if e.dueKm != null}<dt>Fällig bei</dt><dd>{dist(e.dueKm, unit)}</dd>{/if}
        <dt>Intervall</dt><dd>{cardInterval(e, unit).replace(/^Intervall: /, '')}</dd>
        {#if e.assumed}<dt>Angenommen</dt><dd>{UNREC[e.assumed]}</dd>{/if}
      </dl>
      <div class="row">
        <button type="button" class="btn small primary" aria-label="{e.type.label} erfassen" onclick={() => onnew(e.type.id)}>Erfassen</button>
        {#if e.count}<button type="button" class="btn small" aria-label="Verlauf {e.type.label}" onclick={() => onhistory(e.type.id)}>Verlauf ({e.count})</button>{/if}
      </div>
    </div>
  </details>
{/snippet}

{#if !pending && !s.fine.length && !s.open.length}
  <div class="empty">Noch keine Wartungsarten gewählt. <button class="btn" type="button" onclick={ontypes}>Arten auswählen</button></div>
{:else}
  {#if pending}
    <section class="card">
      <h2>Steht an</h2>
      {#each s.due as e (e.type.id)}{@render item(e)}{/each}
      {#each todos as t (t.id)}
        {@const chip = todoChip(t.until, today, session.settings.soonDays)}
        <div class="extra">
          <button type="button" class="edit" title="Bearbeiten" onclick={() => quick.open({ kind: 'todo', carId: car.id, todo: t })}>
            <strong>{t.title}</strong><span class="small muted">Vorgemerkt{t.typeLabel ? ` · ${t.typeLabel}` : ''}</span>
          </button>
          <span class="chip {chip.status}">{chip.text}</span>
          <button
            type="button" class="btn small" aria-label="{t.title} erledigt"
            onclick={() => quick.open({ kind: 'visit', carId: car.id, todo: t, preTypeId: t.typeId })}
          >Erledigt</button>
        </div>
      {/each}
      {#each warnings as w}
        <div class="extra">
          <button type="button" class="edit" title="Reifensätze öffnen" onclick={() => go(`/cars/${car.id}/reifen`)}>
            <strong>{w.name}</strong><span class="small muted">{w.text}</span>
          </button>
          <span class="chip {w.level}">Reifen</span>
        </div>
      {/each}
    </section>
  {/if}
  {#if s.fine.length}
    <section class="card">
      <h2>In Ordnung</h2>
      {#each s.fine as e (e.type.id)}{@render item(e)}{/each}
    </section>
  {/if}
  {#if s.open.length}
    <details class="card wid" open={!pending && !s.fine.length}>
      <summary>
        <div><h2>Noch nicht erfasst ({s.open.length})</h2><div class="small muted">Erscheinen oben, sobald du sie einmal einträgst</div></div>
        <span class="chev" aria-hidden="true">▾</span>
      </summary>
      {#each s.open as e (e.type.id)}{@render item(e)}{/each}
    </details>
  {/if}
{/if}

<style>
  .card > h2 { margin-bottom: 4px; }
  .mrow { border-bottom: 1px solid var(--line); }
  .mrow:last-child { border-bottom: 0; }
  .mrow > summary { list-style: none; cursor: pointer; display: flex; align-items: center; gap: 10px; min-height: 52px; padding: 8px 0; }
  .mrow > summary::-webkit-details-marker { display: none; }
  .txt { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .chev { color: var(--muted); transition: transform .2s; }
  .mrow[open] > summary .chev { transform: rotate(180deg); }
  .dot { flex: none; color: var(--none); }
  .dot.ok { color: var(--ok); } .dot.soon { color: var(--warn); } .dot.overdue { color: var(--bad); }
  .more { display: flex; flex-direction: column; gap: 10px; padding: 0 0 14px 19px; }
  .more .kv { margin: 0; max-width: 420px; }
  .extra { display: flex; align-items: center; gap: 10px; padding: 10px 0; border-top: 1px solid var(--line); }
  .edit { flex: 1; min-width: 0; display: flex; flex-direction: column; gap: 2px; border: 0; background: none; padding: 0; text-align: left; color: inherit; font: inherit; cursor: pointer; overflow-wrap: anywhere; }
</style>
