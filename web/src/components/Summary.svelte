<script>
  // Vorausgefüllte Angaben als eine Zeile; Antippen zeigt die Felder (children).
  let { text, label = 'Angaben ändern', open = $bindable(false), children } = $props();
</script>

{#if open}
  {@render children()}
{:else}
  <button type="button" class="sum" aria-label="{text}: {label}" onclick={() => (open = true)}>
    <span>{text}</span><span class="edit">Ändern</span>
  </button>
{/if}

<style>
  .sum {
    display: flex; justify-content: space-between; align-items: center; gap: 10px; width: 100%; min-height: 40px; padding: 8px 10px;
    border: 0; border-radius: 8px; background: var(--surface-2); color: inherit; text-align: left; cursor: pointer; font-size: .92rem;
  }
  .edit { color: var(--brand); font-weight: 600; font-size: .86rem; }
</style>
