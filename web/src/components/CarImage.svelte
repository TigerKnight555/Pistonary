<script>
  import { ICON } from '../lib/icons.js';

  // Ohne Bild oder bei einem Ladefehler steht das Symbol in gleich großer Fläche.
  let { src = null, alt, lazy = false } = $props();
  let failed = $state(null);
  const shown = $derived(src != null && failed !== src);
</script>

<div class="carimg" aria-hidden={shown ? undefined : 'true'}>
  {#if shown}
    <img {src} {alt} loading={lazy ? 'lazy' : 'eager'} draggable="false" onerror={() => (failed = src)}>
  {:else}
    {@html ICON.car}
  {/if}
</div>
