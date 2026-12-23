<script>
  // Hinweis auf den gespeicherten Stand und die wartenden Tankungen.
  import { offline } from '../lib/offline.svelte.js';
  import { standText } from '../lib/offline.js';
  import { eur, fdate, num } from '../lib/format.js';
  import RefuelDialog from '../views/RefuelDialog.svelte';

  let edit = $state(null);

  const remove = e => {
    if (confirm('Diese noch nicht übertragene Tankung verwerfen?')) offline.remove(e.key);
  };
</script>

{#if offline.stale != null}
  <div class="banner" role="status">Offline. Angezeigt wird der {standText(offline.stale)}. Neue Tankungen werden später übertragen, alles andere braucht eine Verbindung.</div>
{/if}

{#if offline.queue.length}
  <section class="card">
    <header>
      <div>
        <h2>Wartet auf Übertragung</h2>
        <div class="small muted">Nur auf diesem Gerät gespeichert</div>
      </div>
      <button type="button" class="btn small" onclick={offline.flush} disabled={offline.sending}>Jetzt senden</button>
    </header>
    {#each offline.queue as e (e.key)}
      <div class="wait">
        <div>
          <strong>{fdate(e.input.date)}</strong> <span class="small muted">{e.car}</span>
          <div class="small muted num">{num(e.input.liters, 2)} L · {eur(e.input.priceCents)}</div>
          {#if e.error}<div class="errline">{e.error}</div>{/if}
        </div>
        <div class="row">
          <button type="button" class="btn small" disabled={offline.sending} onclick={() => (edit = e)}>Bearbeiten</button>
          <button type="button" class="icon-btn" aria-label="Tankung vom {fdate(e.input.date)} verwerfen" disabled={offline.sending} onclick={() => remove(e)}>✕</button>
        </div>
      </div>
    {/each}
  </section>
{/if}

{#if edit}
  <RefuelDialog
    car={{ id: edit.carId, odoUnit: edit.odoUnit, manufacturer: edit.car, model: '' }}
    refuel={null} pending={edit} refuelings={[]}
    onsaved={() => (edit = null)} onclose={() => (edit = null)}
  />
{/if}

<style>
  .banner { margin-bottom: 14px; }
  section { margin-bottom: 18px; }
  .wait { display: flex; justify-content: space-between; gap: 10px; flex-wrap: wrap; align-items: center; padding: 8px 0; border-top: 1px solid var(--line); }
  .wait > div:first-child { min-width: 0; overflow-wrap: anywhere; }
</style>
