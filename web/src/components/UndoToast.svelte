<script>
  import { undo } from '../lib/undo.svelte.js';
  import { label } from '../lib/undo.js';

  const open = $derived(undo.count > 0 || !!undo.message);
</script>

<!-- Der Bereich bleibt stehen, damit Vorleseprogramme Änderungen melden. -->
<div class="toast" class:on={open} class:act={undo.count > 0} role="status">
  {#if open}
    <span>{undo.message || label(undo.count)}</span>
    {#if undo.count}<button type="button" onclick={undo.restore}>Rückgängig</button>{/if}
  {/if}
</div>

<style>
  .toast { display: flex; align-items: center; max-width: calc(100vw - 24px); width: max-content; }
  .toast:not(.on) { visibility: hidden; }
</style>
