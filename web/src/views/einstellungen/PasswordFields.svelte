<script>
  let { currentPassword = $bindable(), newPassword = $bindable(), repeat = $bindable(), currentLabel = 'Aktuelles Passwort' } = $props();

  let show = $state(false);
  const type = $derived(show ? 'text' : 'password');
  // Beim erneuten Öffnen sind die Felder leer: wieder verdeckt beginnen.
  $effect(() => {
    if (!currentPassword && !newPassword && !repeat) show = false;
  });
</script>

{#snippet field(value, set, autocomplete)}
  <input {type} {autocomplete} autocapitalize="off" spellcheck="false" {value} oninput={e => set(e.currentTarget.value)}>
{/snippet}

<label class="f"><span class="req">{currentLabel}</span>{@render field(currentPassword, v => (currentPassword = v), 'current-password')}</label>
<label class="f">
  <span class="req">Neues Passwort</span>{@render field(newPassword, v => (newPassword = v), 'new-password')}
  <span class="small muted" style="font-weight:400">Mindestens 8 Zeichen</span>
</label>
<label class="f"><span class="req">Neues Passwort wiederholen</span>{@render field(repeat, v => (repeat = v), 'new-password')}</label>
<label class="check"><input type="checkbox" bind:checked={show}> Passwörter anzeigen</label>
