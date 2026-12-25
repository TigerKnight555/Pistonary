<script>
  let { cars, value, onpick } = $props();
  const name = c => `${c.manufacturer} ${c.model}${c.plate ? ` (${c.plate})` : ''}`;
</script>

{#if cars.length > 1}
  <select class="carsel" aria-label="Fahrzeug" {value} onchange={e => onpick(Number(e.currentTarget.value))}>
    {#each cars as c (c.id)}<option value={c.id}>{name(c)}</option>{/each}
  </select>
{:else if cars.length}
  <span class="muted one">{name(cars[0])}</span>
{/if}

<style>
  .carsel { width: auto; min-width: 0; max-width: 320px; font-weight: 600; text-overflow: ellipsis; }
  .one { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  @media (max-width: 760px) { .carsel { flex: 1; } }
</style>
