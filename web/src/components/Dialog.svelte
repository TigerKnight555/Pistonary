<script>
  // Wiederverwendbarer Dialog auf Basis von <dialog>. children = Inhalt, actions = Fußzeile.
  let { open = false, title, onsubmit, onclose, children, actions } = $props();
  let el = $state(null);

  $effect(() => {
    if (!el) return;
    if (open && !el.open) {
      el.showModal();
      const first = el.querySelector('input:not([type=hidden]),select,textarea');
      if (first && window.innerWidth > 760) first.focus();
    } else if (!open && el.open) el.close();
  });
</script>

<dialog bind:this={el} {onclose}>
  <form
    novalidate
    onsubmit={e => {
      e.preventDefault();
      onsubmit?.(e);
    }}
  >
    <div class="dh"><h2>{title}</h2></div>
    <div class="db">{@render children?.()}</div>
    <div class="df">{@render actions?.()}</div>
  </form>
</dialog>
