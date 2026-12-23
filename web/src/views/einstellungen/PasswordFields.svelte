<script>
  let { currentPassword = $bindable(), newPassword = $bindable(), repeat = $bindable(), currentLabel = 'Aktuelles Passwort' } = $props();
</script>

<label class="f"><span class="req">{currentLabel}</span><input type="password" autocomplete="current-password" bind:value={currentPassword}></label>
<label class="f">
  <span class="req">Neues Passwort</span><input type="password" autocomplete="new-password" bind:value={newPassword}>
  <span class="small muted" style="font-weight:400">Mindestens 8 Zeichen</span>
</label>
<label class="f"><span class="req">Neues Passwort wiederholen</span><input type="password" autocomplete="new-password" bind:value={repeat}></label>
