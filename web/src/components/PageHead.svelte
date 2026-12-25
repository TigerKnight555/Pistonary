<script>
  import CarSelect from './CarSelect.svelte';
  import Menu from './Menu.svelte';

  // sel: Fahrzeugauswahl der Seite (carSelection), steht neben dem Titel. menu: seltene Aktionen hinter „⋯“.
  let { title, sub = '', sel = null, menu = null, children } = $props();
</script>

<div class="pagehead">
  <div class="ph" class:full={sel || menu}>
    <div class="line">
      <h1>{title}</h1>
      {#if sel?.car}<CarSelect cars={sel.cars} value={sel.car.id} onpick={sel.pick} />{/if}
      {#if menu}<div class="more"><Menu>{@render menu()}</Menu></div>{/if}
    </div>
    {#if sub}<div class="muted">{sub}</div>{/if}
  </div>
  {#if children}<div class="row">{@render children()}</div>{/if}
</div>

<style>
  .ph { min-width: 0; }
  .line { display: flex; align-items: center; gap: 12px; }
  @media (max-width: 760px) {
    .full { width: 100%; }
    .more { margin-left: auto; }
  }
</style>
