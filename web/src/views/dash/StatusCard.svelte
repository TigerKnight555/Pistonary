<script>
  import { go } from '../../lib/router.svelte.js';
  import { statusSummary } from '../../lib/dashboard.js';

  let { car, overview, error } = $props();

  const s = $derived(overview ? statusSummary(overview.types) : null);
  const COLORS = { ok: 'ok', soon: 'warn', overdue: 'bad', none: 'text' };
</script>

{#if !s}
  <section class="card">
    <div class="label">Wartungsstatus</div>
    {#if error}<div class="errline">{error}</div>{:else}<p class="muted">Wird geladen …</p>{/if}
  </section>
{:else}
  <details class="card wid stripe {s.worst}">
    <summary>
      <div>
        <div class="label">Wartungsstatus</div>
        <h3 style="color:var(--{COLORS[s.worst]})">{s.title}</h3>
        <div class="small muted">{s.counts.overdue} überfällig · {s.counts.soon} bald · {s.counts.ok} OK · {s.counts.none} nicht erfasst</div>
      </div>
      <span class="chev" aria-hidden="true">▾</span>
    </summary>
    {#if error}<div class="errline">{error}</div>{/if}
    <div class="row" style="margin-top:12px">
      {#each s.tracked as e (e.type.id)}
        <span class="chip {e.status}"><span class="dot"></span>{e.type.label}</span>
      {:else}
        <span class="muted">Keine Kategorien gewählt.</span>
      {/each}
    </div>
    <div class="row" style="margin-top:12px">
      <button type="button" class="btn small" onclick={() => go(`/wartung/${car.id}`)}>Zur Wartungsübersicht</button>
    </div>
  </details>
{/if}
