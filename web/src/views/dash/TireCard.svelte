<script>
  // Nur sichtbar, wenn Reifensätze erfasst sind.
  import { go } from '../../lib/router.svelte.js';
  import { dist } from '../../lib/maint.js';
  import { TIRE_SEASONS } from '../../lib/garage.js';

  let { car, tires, error } = $props();

  const sets = $derived(tires?.sets ?? []);
  const mounted = $derived(sets.find(t => t.mounted));
  const stored = $derived(sets.filter(t => !t.mounted && t.storage));
  const warnings = $derived(sets.flatMap(t => t.warnings.map(w => ({ ...w, name: t.name }))));
</script>

{#if error}<div class="errline">{error}</div>{/if}
{#if sets.length}
  <section class="card">
    <header>
      <div>
        <h2>Reifen</h2>
        <div class="small muted">
          {#if mounted}
            Montiert: <strong>{mounted.name}</strong> ({TIRE_SEASONS[mounted.season]}) · {mounted.kmIncomplete ? 'mind. ' : ''}{dist(mounted.km, car.odoUnit)} gefahren
          {:else}
            Kein Satz als montiert erfasst
          {/if}
        </div>
      </div>
      <button type="button" class="btn small" onclick={() => go(`/cars/${car.id}/reifen`)}>Reifensätze</button>
    </header>
    {#each warnings as w}<div class="remain {w.level}" style="margin-top:6px"><strong>{w.name}:</strong> {w.text}</div>{/each}
    {#each stored as t (t.id)}<div class="small muted">{t.name} liegt: {t.storage}</div>{/each}
  </section>
{/if}
