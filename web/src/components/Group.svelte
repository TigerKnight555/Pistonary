<script>
  // Aufklappbare Gruppe; Karten darin verlieren ihren eigenen Rahmen.
  let { title, hint = '', open = $bindable(false), children } = $props();
</script>

<details class="card wid group" bind:open>
  <summary>
    <div><h2>{title}</h2>{#if hint}<div class="small muted">{hint}</div>{/if}</div>
    <span class="chev" aria-hidden="true">▾</span>
  </summary>
  <div class="in">{@render children()}</div>
</details>

<style>
  .in { margin-top: 14px; display: flex; flex-direction: column; gap: 16px; }
  .in > :global(.card) { border: 0; border-top: 1px solid var(--line); border-radius: 0; padding: 14px 0 0; }
  .in :global(.card h2) { font-size: 1.05rem; }
</style>
