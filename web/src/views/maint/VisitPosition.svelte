<script>
  import { untrack } from 'svelte';
  import { SEASONS, TIRE_KEYS, effectiveTireSet } from '../../lib/maint.js';
  import { TIRE_SEASONS } from '../../lib/garage.js';
  import { num } from '../../lib/format.js';
  import Summary from '../../components/Summary.svelte';

  // targets: genauere Arten für eine frühere Sammelart.
  let { pos = $bindable(), unit, sets = [], suggestedId = null, targets = [], onassign, onremove } = $props();

  const oilText = $derived([pos.oilSpec, pos.oilLiters && `${num(Number(pos.oilLiters), 1)} L`, pos.oilNorm].filter(Boolean).join(' · '));
  let oilOpen = $state(untrack(() => !oilText));

  const set = $derived(sets.find(s => s.id === effectiveTireSet(pos, suggestedId)));

  // Der Satz bestimmt die Saison; eine abweichende Saison hebt die Zuordnung auf.
  function pickSet(e) {
    const picked = sets.find(s => s.id === Number(e.currentTarget.value));
    pos.tireSetId = picked?.id ?? '';
    if (picked) pos.tireSeason = picked.season;
  }
  function pickSeason(e) {
    pos.tireSeason = e.currentTarget.value;
    // Ab jetzt selbst gewählt: ein anderes Datum ändert den Satz nicht mehr.
    pos.tireSetId = set?.season === pos.tireSeason ? set.id : '';
  }
</script>

<div class="pos">
  <div class="head">
    <strong>{pos.label}</strong>
    <input type="number" min="0" step="0.01" inputmode="decimal" placeholder="Kosten €" aria-label="Kosten {pos.label} in Euro" bind:value={pos.cost}>
    <button type="button" class="icon-btn" aria-label="{pos.label} entfernen" onclick={onremove}>✕</button>
  </div>
  {#if targets.length}
    <div class="row small assign">
      <span class="muted">Genauer zuordnen:</span>
      {#each targets as t (t.id)}<button type="button" class="chip" onclick={() => onassign(t)}>{t.label}</button>{/each}
    </div>
  {/if}
  <div class="fgrid det">
    {#if pos.typeKey === 'other'}
      <label class="f"><span class="req">Bezeichnung</span><input type="text" bind:value={pos.title}></label>
    {/if}
    {#if TIRE_KEYS.includes(pos.typeKey) && sets.length}
      <label class="f">
        <span>{pos.typeKey === 'tire_change' ? 'Montierter Reifensatz' : 'Neuer Reifensatz'}</span>
        <select value={set?.id ?? ''} onchange={pickSet}>
          <option value="">Ohne Zuordnung</option>
          {#each sets as s (s.id)}<option value={s.id}>{s.name} ({TIRE_SEASONS[s.season]})</option>{/each}
        </select>
      </label>
    {/if}
    {#if pos.typeKey === 'tire_change'}
      <label class="f">
        <span>Jetzt montiert</span>
        <select value={set?.season ?? pos.tireSeason} onchange={pickSeason}>
          <option value="">–</option>
          {#each Object.entries(SEASONS) as [k, l]}<option value={k}>{l}</option>{/each}
        </select>
      </label>
    {/if}
    {#if pos.typeKey === 'oil_change'}
      {#if oilOpen}
        <label class="f"><span>Ölsorte</span><input type="text" list="oils" bind:value={pos.oilSpec}></label>
        <label class="f"><span>Menge (L)</span><input type="number" min="0" step="0.1" inputmode="decimal" bind:value={pos.oilLiters}></label>
        <label class="f"><span>Freigabe</span><input type="text" placeholder="z. B. VW 504 00" bind:value={pos.oilNorm}></label>
      {:else}
        <div style="grid-column:1/-1"><Summary bind:open={oilOpen} text={oilText} label="Öl ändern" /></div>
      {/if}
    {/if}
    {#if pos.open}
      <label class="f"><span>Nächstes Mal am (statt Intervall)</span><input type="date" bind:value={pos.dueDate}></label>
      <label class="f"><span>Nächstes Mal bei ({unit === 'mi' ? 'Meilen' : 'km'})</span><input type="number" min="0" step="any" inputmode="decimal" bind:value={pos.dueKm}></label>
      <label class="f"><span>Notiz</span><input type="text" bind:value={pos.notes}></label>
    {/if}
  </div>
  <button type="button" class="more" aria-expanded={pos.open} onclick={() => (pos.open = !pos.open)}>
    {pos.open ? 'Weniger anzeigen' : 'Eigene Fälligkeit, Notiz'}
  </button>
</div>

<style>
  .pos { border: 1px solid var(--line); border-radius: 8px; padding: 8px 10px; margin-bottom: 8px; }
  .head { display: grid; grid-template-columns: 1fr 110px auto; gap: 8px; align-items: center; }
  .det { grid-template-columns: repeat(auto-fit, minmax(130px, 1fr)); align-items: end; gap: 8px 12px; margin-top: 8px; }
  .det:empty { display: none; }
  .assign { margin-top: 8px; gap: 6px; }
  button.chip { cursor: pointer; font-family: inherit; color: inherit; }
  .more { border: 0; background: none; padding: 6px 0 0; font-size: .82rem; color: var(--muted); cursor: pointer; text-decoration: underline; }
</style>
