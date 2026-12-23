<script>
  import { quick } from '../../lib/quick.svelte.js';
  import { todoChip } from '../../lib/dashboard.js';
  import { session } from '../../lib/session.svelte.js';

  let { car, todos, error, today } = $props();
</script>

<section class="card">
  <header>
    <div>
      <h2>Vorgemerkt</h2>
      <div class="small muted">Was ansteht, aber noch nicht gemacht ist</div>
    </div>
    <button type="button" class="btn small" onclick={() => quick.open({ kind: 'todo', carId: car.id })}>+ Vormerken</button>
  </header>
  {#if error}<div class="errline">{error}</div>{/if}
  {#if !todos}
    {#if !error}<p class="muted">Wird geladen …</p>{/if}
  {:else if todos.length}
    <div class="next">
      {#each todos as t (t.id)}
        {@const chip = todoChip(t.until, today, session.settings.soonDays)}
        <div>
          <span class="chip {chip.status}">{chip.text}</span>
          <button type="button" class="edit" title="Bearbeiten" onclick={() => quick.open({ kind: 'todo', carId: car.id, todo: t })}>
            <strong>{t.title}</strong>
            {#if t.typeLabel}<span class="small muted">{t.typeLabel}</span>{/if}
            {#if t.notes}<span class="small muted">{t.notes}</span>{/if}
          </button>
          <button
            type="button" class="btn small primary" aria-label="{t.title} erledigt"
            onclick={() => quick.open({ kind: 'visit', carId: car.id, todo: t, preTypeId: t.typeId })}
          >Erledigt</button>
        </div>
      {/each}
    </div>
  {:else}
    <p class="muted small">Nichts vorgemerkt. Hier landen Arbeiten wie „Bremsen vorn beim nächsten Mal“ oder „Rost an der Schwelle beobachten“.</p>
  {/if}
</section>

<style>
  .edit {
    display: flex; flex-direction: column; align-items: flex-start; text-align: left; min-width: 0;
    background: none; border: 0; padding: 0; color: inherit; font: inherit; cursor: pointer; overflow-wrap: anywhere;
  }
</style>
