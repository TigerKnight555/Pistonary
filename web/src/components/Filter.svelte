<script>
  // Eingeklappte Filterfelder. active: Zahl der gesetzten Filter.
  import { untrack } from 'svelte';
  let { active = 0, onreset, children } = $props();
  let open = $state(untrack(() => active > 0));
</script>

<div class="filter">
  <div class="row">
    <button type="button" class="btn small" aria-expanded={open} onclick={() => (open = !open)}>Filter{active ? ` (${active})` : ''} <span aria-hidden="true">{open ? '▴' : '▾'}</span></button>
    {#if active}<button type="button" class="btn ghost small" onclick={onreset}>Zurücksetzen</button>{/if}
  </div>
  {#if open}<div class="fgrid">{@render children()}</div>{/if}
</div>

<style>
  .filter { display: flex; flex-direction: column; gap: 10px; margin-bottom: 12px; }
</style>
