<script>
  // Blättern; unsichtbar, solange alles auf die kleinste Seite passt.
  let { count, page = $bindable(0), pageSize = $bindable(10) } = $props();
  const SIZES = [10, 25, 50];
  const pages = $derived(Math.max(1, Math.ceil(count / pageSize)));
  const pg = $derived(Math.min(page, pages - 1));
</script>

{#if count > SIZES[0]}
  <div class="pager">
    <span class="muted">{pg * pageSize + 1}–{Math.min(count, pg * pageSize + pageSize)} von {count}</span>
    <div class="row">
      <select aria-label="Einträge pro Seite" style="width:auto" bind:value={pageSize} onchange={() => (page = 0)}>
        {#each SIZES as n}<option value={n}>{n}</option>{/each}
      </select>
      <button type="button" class="btn" disabled={pg <= 0} onclick={() => (page = pg - 1)}>Zurück</button>
      <button type="button" class="btn" disabled={pg >= pages - 1} onclick={() => (page = pg + 1)}>Weiter</button>
    </div>
  </div>
{/if}
