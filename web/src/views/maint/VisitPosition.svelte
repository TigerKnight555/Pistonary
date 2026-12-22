<script>
  import { SEASONS } from '../../lib/maint.js';

  let { pos = $bindable(), unit } = $props();
</script>

<div>
  <div class="row" style="justify-content:space-between">
    <label class="check"><input type="checkbox" bind:checked={pos.on} onchange={() => (pos.open = pos.on)}>{pos.label}</label>
    {#if pos.on}
      <button type="button" class="btn ghost small" aria-expanded={pos.open} onclick={() => (pos.open = !pos.open)}>Details {pos.open ? '▲' : '▼'}</button>
    {/if}
  </div>
  {#if pos.on && (pos.open || (pos.typeKey === 'other' && !pos.title))}
    <div class="fgrid det">
      {#if pos.typeKey === 'other'}
        <label class="f"><span class="req">Bezeichnung</span><input type="text" bind:value={pos.title} onfocus={() => (pos.open = true)}></label>
      {/if}
      {#if pos.typeKey === 'tire_change'}
        <label class="f">
          <span>Jetzt montiert</span>
          <select bind:value={pos.tireSeason}>
            <option value="">–</option>
            {#each Object.entries(SEASONS) as [k, l]}<option value={k}>{l}</option>{/each}
          </select>
        </label>
      {/if}
      {#if pos.typeKey === 'oil_change'}
        <label class="f"><span>Ölsorte</span><input type="text" list="oils" bind:value={pos.oilSpec}></label>
        <label class="f"><span>Menge (L)</span><input type="number" min="0" step="0.1" bind:value={pos.oilLiters}></label>
        <label class="f"><span>Freigabe</span><input type="text" placeholder="z. B. VW 504 00" bind:value={pos.oilNorm}></label>
      {/if}
      <label class="f"><span>Kosten dieser Position (€)</span><input type="number" min="0" step="0.01" bind:value={pos.cost}></label>
      <label class="f"><span>Nächste Fälligkeit am (selbst festgelegt)</span><input type="date" bind:value={pos.dueDate}></label>
      <label class="f"><span>Fällig bei ({unit === 'mi' ? 'Meilen' : 'km'})</span><input type="number" min="0" step="any" bind:value={pos.dueKm}></label>
      <label class="f"><span>Notiz</span><input type="text" bind:value={pos.notes}></label>
    </div>
  {/if}
</div>

<style>
  .det { margin: 4px 0 10px 26px; grid-template-columns: repeat(auto-fit, minmax(130px, 1fr)); align-items: end; }
</style>
