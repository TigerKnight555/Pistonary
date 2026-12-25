<script>
  import { resource } from '../../lib/resource.svelte.js';
  import { num, fdate } from '../../lib/format.js';
  import { dist } from '../../lib/maint.js';
  import { TIRE_SEASONS } from '../../lib/garage.js';
  import TireDialog from './TireDialog.svelte';

  let { car } = $props();

  const tires = resource(() => `/api/cars/${car.id}/tires`);
  let dlg = $state(null); // null | { item }
</script>

<section class="card">
  <header>
    <div>
      <h2>Reifensätze</h2>
      <div class="small muted">Welcher Satz montiert ist, ergibt sich aus dem letzten Reifenwechsel unter <a href="#/wartung/{car.id}">Wartung</a>.</div>
    </div>
    <button type="button" class="btn primary" onclick={() => (dlg = { item: null })}>+ Reifensatz</button>
  </header>
  {#if tires.error}<div class="errline">{tires.error}</div>{/if}
  {#if !tires.data}
    {#if !tires.error}<p class="muted">Wird geladen …</p>{/if}
  {:else if !tires.data.sets.length}
    <div class="empty">Noch keine Reifensätze. Lege z. B. „Sommer“ und „Winter“ an. Beim Reifenwechsel wählst du dann den montierten Satz.</div>
  {:else}
    <div class="sets">
      {#each tires.data.sets as t (t.id)}
        <div class="set">
          <div class="row" style="justify-content:space-between">
            <strong>{t.name}</strong>
            <span class="row" style="gap:6px">
              <span class="chip">{TIRE_SEASONS[t.season]}</span>
              {#if t.mounted}<span class="chip ok">montiert</span>{/if}
            </span>
          </div>
          <dl class="kv">
            {#if t.size}<dt>Dimension</dt><dd>{t.size}</dd>{/if}
            {#if t.brand}<dt>Reifen</dt><dd>{t.brand}</dd>{/if}
            {#if t.dot}<dt>DOT</dt><dd>{t.dot}{t.ageYears == null ? '' : ` (${num(Math.floor(t.ageYears * 10) / 10, 1)} J.)`}</dd>{/if}
            {#if t.treadMm != null}<dt>Profil</dt><dd>{num(t.treadMm, 1)} mm{#if t.treadDate}{' '}<span class="muted">({fdate(t.treadDate)})</span>{/if}</dd>{/if}
            <dt>Gefahren</dt><dd>{t.kmIncomplete ? 'mind. ' : ''}{dist(t.km, car.odoUnit)}</dd>
            {#if t.mounted}<dt>Lagerort</dt><dd>am Auto</dd>{:else if t.storage}<dt>Lagerort</dt><dd>{t.storage}</dd>{/if}
          </dl>
          {#if t.kmIncomplete}<div class="small muted">Bei mindestens einem Reifenwechsel fehlt der Tachostand.</div>{/if}
          {#if t.notes}<div class="small muted">{t.notes}</div>{/if}
          {#each t.warnings as w}<div class="remain {w.level}">{w.text}</div>{/each}
          <div class="acts"><button type="button" class="btn" onclick={() => (dlg = { item: t })}>Bearbeiten</button></div>
        </div>
      {/each}
    </div>
    <p class="small muted" style="margin-bottom:0">Das Alter zählt ab der Herstellung laut DOT, nicht ab Kauf.</p>
  {/if}
</section>

<style>
  .sets { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 300px), 1fr)); gap: 12px; }
  .set { display: flex; flex-direction: column; gap: 10px; border: 1px solid var(--line); border-radius: var(--r); padding: 12px 14px; }
  .set .kv { margin: 0; }
  .acts { margin-top: auto; }
</style>

{#if dlg}
  <TireDialog {car} item={dlg.item} onclose={() => (dlg = null)} />
{/if}
