<script>
  // Pflicht nach einem vom Admin gesetzten Passwort; der Server sperrt alles andere.
  import { api } from '../lib/api.js';
  import { LOGO } from '../lib/icons.js';
  import PasswordFields from './einstellungen/PasswordFields.svelte';

  let { onDone, onLogout } = $props();

  let currentPassword = $state('');
  let newPassword = $state('');
  let repeat = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e) {
    e.preventDefault();
    error = '';
    if (newPassword !== repeat) return (error = 'Die neuen Passwörter stimmen nicht überein.');
    busy = true;
    try {
      onDone(await api.put('/api/account/password', { currentPassword, newPassword }));
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }
</script>

<div class="login">
  <div class="card">
    <div class="brandmark" style="padding:0">{@html LOGO}<span>Pistonary</span></div>
    <p style="margin:0">Dein Passwort wurde von einem Admin gesetzt. Bitte wähle jetzt ein eigenes.</p>
    <form class="fgrid" style="grid-template-columns:1fr" novalidate onsubmit={submit}>
      <PasswordFields bind:currentPassword bind:newPassword bind:repeat currentLabel="Vorläufiges Passwort" />
      <div class="errline" role="alert">{error}</div>
      <button class="btn primary" type="submit" disabled={busy}>Passwort ändern</button>
      <button class="btn ghost" type="button" onclick={onLogout}>Abmelden</button>
    </form>
  </div>
</div>
