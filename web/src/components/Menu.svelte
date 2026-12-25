<script>
  // Knopf „⋯“ für seltene Aktionen. children: Knöpfe und Links, ein Klick darauf schließt das Menü.
  let { children } = $props();

  let open = $state(false);
  let root = $state();
</script>

<svelte:window
  onpointerdown={e => { if (open && !root?.contains(e.target)) open = false; }}
  onkeydown={e => { if (e.key === 'Escape') open = false; }}
/>

<div class="menu" bind:this={root}>
  <button type="button" class="btn dots3" aria-label="Weitere Aktionen" aria-expanded={open} onclick={() => (open = !open)}>⋯</button>
  {#if open}
    <!-- Der Klick kommt immer von einem Knopf oder Link darin, auch per Tastatur. -->
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="pop" onclick={() => (open = false)}>{@render children()}</div>
  {/if}
</div>

<style>
  .menu { position: relative; }
  .dots3 { padding: 8px 12px; font-size: 1.2rem; line-height: 1; }
  .pop {
    position: absolute; right: 0; top: calc(100% + 4px); z-index: 15; min-width: 220px; padding: 6px; display: flex; flex-direction: column;
    background: var(--surface); border: 1px solid var(--line); border-radius: var(--r); box-shadow: 0 8px 24px rgba(0, 0, 0, .18);
  }
  .pop :global(:is(a, button)) {
    display: block; width: 100%; min-height: 44px; padding: 10px 12px; border: 0; border-radius: 6px; background: none; color: inherit;
    font-weight: 600; text-align: left; text-decoration: none; cursor: pointer; white-space: nowrap;
  }
  .pop :global(:is(a, button):hover) { background: var(--surface-2); }
</style>
