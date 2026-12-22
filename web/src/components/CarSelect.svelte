<script>
  let { cars, value, onpick } = $props();
</script>

{#if cars.length > 1}
  <label class="f" style="max-width:320px">
    <span>Fahrzeug</span>
    <select {value} onchange={e => onpick(Number(e.currentTarget.value))}>
      {#each cars as c (c.id)}<option value={c.id}>{c.manufacturer} {c.model}{c.plate ? ` (${c.plate})` : ''}</option>{/each}
    </select>
  </label>
{/if}
