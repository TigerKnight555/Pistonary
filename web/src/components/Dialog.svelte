<script>
  // Wiederverwendbarer Dialog auf Basis von <dialog>. children = Inhalt, actions = Fußzeile.
  // locked: Escape schließt nicht, etwa während gespeichert wird.
  let { open = false, title, onsubmit, onclose, locked = false, children, actions } = $props();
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

<!-- Auch die Taste abfangen: Browser ignorieren ein zweites preventDefault auf cancel. -->
<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<dialog
  bind:this={el}
  {onclose}
  oncancel={e => locked && e.preventDefault()}
  onkeydown={e => locked && e.key === 'Escape' && e.preventDefault()}
>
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
