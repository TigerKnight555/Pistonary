<script>
  // Vorschaubilder mit Großansicht (Pfeiltasten, Escape). items: {key, url, label}.
  let { items, onremove = null, disabled = false } = $props();

  let index = $state(null);
  let el = $state(null);
  const shown = $derived(index == null ? null : items[index]);

  $effect(() => {
    if (!el) return;
    if (shown && !el.open) el.showModal();
    else if (!shown && el.open) el.close();
  });

  const step = d => (index = (index + d + items.length) % items.length);
  function keys(e) {
    // Escape selbst behandeln: sonst kann der Browser den Dialog darunter mit schließen.
    if (e.key === 'Escape') index = null;
    else if (e.key === 'ArrowLeft') step(-1);
    else if (e.key === 'ArrowRight') step(1);
    else return;
    e.preventDefault();
  }
</script>

<div class="row" style="gap:12px">
  {#each items as a, i (a.key)}
    <span class="thumb">
      <button type="button" class="open" aria-label="{a.label} {i + 1} vergrößern" onclick={() => (index = i)}>
        <img src={a.url} alt="{a.label} {i + 1}" loading="lazy">
      </button>
      {#if onremove}
        <button type="button" class="icon-btn del" aria-label="{a.label} {i + 1} entfernen" {disabled} onclick={() => onremove(a.key)}>✕</button>
      {/if}
    </span>
  {/each}
</div>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_click_events_have_key_events -->
<dialog bind:this={el} class="lightbox" aria-label="Bild in Großansicht" onclose={() => (index = null)} onkeydown={keys} onclick={e => e.target === el && (index = null)}>
  {#if shown}
    <img src={shown.url} alt="{shown.label} {index + 1}">
    <div class="bar">
      {#if items.length > 1}<button type="button" class="btn" aria-label="Vorheriges Bild" onclick={() => step(-1)}>‹</button>{/if}
      <span class="small">{shown.label} {index + 1} von {items.length}</span>
      {#if items.length > 1}<button type="button" class="btn" aria-label="Nächstes Bild" onclick={() => step(1)}>›</button>{/if}
      <button type="button" class="btn" onclick={() => (index = null)}>Schließen</button>
    </div>
  {/if}
</dialog>

<style>
  .thumb { position: relative; display: inline-block; }
  .open { border: 0; background: none; padding: 0; cursor: zoom-in; display: block; }
  .open img { width: 76px; height: 76px; object-fit: cover; border-radius: 8px; border: 1px solid var(--line); background: var(--surface-2); display: block; }
  .del { position: absolute; top: -8px; right: -8px; background: var(--surface); border: 1px solid var(--line); border-radius: 50%; padding: 2px 6px; }
  .lightbox { width: min(1000px, calc(100vw - 16px)); }
  .lightbox img { display: block; width: 100%; max-height: calc(100vh - 110px); max-height: calc(100dvh - 110px - env(safe-area-inset-top, 0px) - env(safe-area-inset-bottom, 0px)); object-fit: contain; }
  .bar { display: flex; gap: 8px; align-items: center; justify-content: center; flex-wrap: wrap; padding: 8px; }
</style>
