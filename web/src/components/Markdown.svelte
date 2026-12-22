<script>
  import { parseMarkdown } from '../lib/markdown.js';

  let { source } = $props();
  const blocks = $derived(parseMarkdown(source));
</script>

{#snippet inline(parts)}
  {#each parts as p}{#if p.type === 'bold'}<strong>{p.text}</strong>{:else if p.type === 'code'}<code>{p.text}</code>{:else}{p.text}{/if}{/each}
{/snippet}

<div class="md">
  {#each blocks as b}
    {#if b.type === 'heading'}
      <h3>{@render inline(b.parts)}</h3>
    {:else if b.type === 'list'}
      <svelte:element this={b.ordered ? 'ol' : 'ul'}>
        {#each b.items as item}<li>{@render inline(item)}</li>{/each}
      </svelte:element>
    {:else if b.type === 'code'}
      <pre><code>{b.text}</code></pre>
    {:else}
      <p>{@render inline(b.parts)}</p>
    {/if}
  {/each}
</div>

<style>
  .md { display: flex; flex-direction: column; gap: 10px; overflow-wrap: anywhere; }
  .md > :global(*) { margin: 0; }
  .md > :global(ul), .md > :global(ol) { padding-left: 1.4em; }
  code { font-family: ui-monospace, Consolas, monospace; font-size: .88em; background: var(--surface-2); border-radius: 4px; padding: 1px 4px; }
  pre { background: var(--surface-2); border: 1px solid var(--line); border-radius: 8px; padding: 10px 12px; overflow-x: auto; }
  pre code { background: none; padding: 0; overflow-wrap: normal; }
</style>
