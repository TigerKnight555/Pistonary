<script>
  // Tachostand mit wählbarer Einheit. odo = Einheit der Eingabe, unit = Tacho des
  // Fahrzeugs (Vorgabe), oldKm = bisheriger oder vorbelegter Wert.
  import { odoHint, switchOdo } from '../lib/format.js';

  let { value = $bindable(), odo = $bindable(), unit, oldKm = null, required = false } = $props();

  const uid = $props.id();
  const hint = $derived(odoHint(value, odo, unit, oldKm));

  function pick(next) {
    value = switchOdo(value, odo, next, oldKm);
    odo = next;
  }
</script>

<div class="field">
  <label class="f" for={uid}><span class:req={required}>Tachostand ({odo === 'mi' ? 'Meilen' : 'km'})</span></label>
  <div class="line">
    <input id={uid} type="number" min="0" step="any" inputmode="decimal" bind:value>
    <div class="seg" role="group" aria-label="Einheit des Tachostands">
      <button type="button" aria-pressed={odo !== 'mi'} aria-label="Kilometer" onclick={() => pick('km')}>km</button>
      <button type="button" aria-pressed={odo === 'mi'} aria-label="Meilen" onclick={() => pick('mi')}>mi</button>
    </div>
  </div>
  {#if hint}<span class="small muted">{hint}</span>{/if}
</div>

<style>
  .field { display: flex; flex-direction: column; gap: 4px; min-width: 0; }
  .line { display: flex; gap: 6px; }
  .line input { flex: 1; min-width: 0; }
</style>
