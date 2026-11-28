<script>
  let { title, sub = '', children } = $props();
</script>

<div class="pagehead">
  <div>
    <h1>{title}</h1>
    {#if sub}<div class="muted">{sub}</div>{/if}
  </div>
  <div class="row">{@render children?.()}</div>
</div>
