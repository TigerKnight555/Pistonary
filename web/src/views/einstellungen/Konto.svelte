<script>
  import { offline } from '../../lib/offline.svelte.js';
  import { api } from '../../lib/api.js';
  import { session } from '../../lib/session.svelte.js';
  import Dialog from '../../components/Dialog.svelte';
  import PasswordFields from './PasswordFields.svelte';
  import { accountShareText } from '../../lib/share.js';

  let { onLogout } = $props();

  let name = $state(session.user.name);
  let email = $state(session.user.email);
  let emailPassword = $state('');
  let currentPassword = $state('');
  let newPassword = $state('');
  let repeat = $state('');
  let notice = $state('');
  let error = $state('');
  let busy = $state(false);

  // dlg: null, 'password' oder 'delete'
  let dlg = $state(null);
  let dlgError = $state('');
  let deletePassword = $state('');
  let confirmText = $state('');
  let sharedPeople = $state(null); // null = noch unbekannt

  const emailChanged = $derived(email.trim().toLowerCase() !== session.user.email);

  async function run(work, done) {
    if (busy) return;
    busy = true;
    notice = error = dlgError = '';
    try {
      await work();
      notice = done;
    } catch (e) {
      if (dlg) dlgError = e.message;
      else error = e.message;
    } finally {
      busy = false;
    }
  }

  function saveProfile(e) {
    e.preventDefault();
    run(async () => {
      session.user = await api.patch('/api/account', { name, email, currentPassword: emailPassword });
      name = session.user.name;
      email = session.user.email;
      emailPassword = '';
    }, 'Gespeichert.');
  }

  function open(which) {
    dlg = which;
    if (which === 'delete') {
      sharedPeople = null;
      api.get('/api/account/sharing').then(
        r => (sharedPeople = r.people),
        e => (dlgError = e.message),
      );
    }
    dlgError = currentPassword = newPassword = repeat = deletePassword = confirmText = '';
  }

  function changePassword() {
    if (newPassword !== repeat) return (dlgError = 'Die neuen Passwörter stimmen nicht überein.');
    run(async () => {
      session.user = await api.put('/api/account/password', { currentPassword, newPassword });
      dlg = null;
    }, 'Passwort geändert. Andere Geräte wurden abgemeldet, die Kalender-Adresse gilt nicht mehr.');
  }

  const logoutOthers = () => run(() => api.post('/api/account/logout-others'), 'Alle anderen Geräte wurden abgemeldet.');

  function deleteAccount() {
    run(async () => {
      await api.del('/api/account', { password: deletePassword, confirm: confirmText });
      await offline.wipe();
      session.user = null;
    }, '');
  }
</script>

<section class="card">
  <header><h2>Konto</h2></header>
  <form class="fgrid" style="max-width:560px" novalidate onsubmit={saveProfile}>
    <label class="f"><span class="req">Name</span><input type="text" autocomplete="name" bind:value={name}></label>
    <label class="f"><span class="req">E-Mail</span><input type="email" autocomplete="username" bind:value={email}></label>
    {#if emailChanged}
      <label class="f"><span class="req">Aktuelles Passwort</span><input type="password" autocomplete="current-password" bind:value={emailPassword}></label>
    {/if}
    <div style="align-self:end"><button type="submit" class="btn primary" disabled={busy}>Speichern</button></div>
  </form>
  <div class="errline" role="alert">{error}</div>
  {#if notice}<p><span class="chip ok" style="white-space:normal">{notice}</span></p>{/if}
  <div class="row">
    <button type="button" class="btn" onclick={() => open('password')}>Passwort ändern</button>
    <button type="button" class="btn" onclick={logoutOthers} disabled={busy}>Alle anderen Geräte abmelden</button>
    <button type="button" class="btn" onclick={onLogout}>Abmelden</button>
  </div>
  <p class="row" style="margin:16px 0 0"><button type="button" class="btn danger" onclick={() => open('delete')}>Konto löschen</button></p>
</section>

<Dialog open={dlg === 'password'} title="Passwort ändern" onsubmit={changePassword} onclose={() => (dlg = null)} locked={busy}>
  {#snippet children()}
    <PasswordFields bind:currentPassword bind:newPassword bind:repeat />
    <div class="errline" role="alert">{dlgError}</div>
  {/snippet}
  {#snippet actions()}
    <button type="button" class="btn" onclick={() => (dlg = null)} disabled={busy}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy}>Ändern</button>
  {/snippet}
</Dialog>

<Dialog open={dlg === 'delete'} title="Konto löschen" onsubmit={deleteAccount} onclose={() => (dlg = null)} locked={busy}>
  {#snippet children()}
    <p style="margin:0">Dein Konto, alle deine Fahrzeuge mit sämtlichen Einträgen, Bildern und Belegen werden endgültig gelöscht.{accountShareText(sharedPeople)}</p>
    <label class="f"><span class="req">Passwort</span><input type="password" autocomplete="current-password" bind:value={deletePassword}></label>
    <label class="f"><span class="req">Zur Bestätigung LÖSCHEN eintippen</span><input type="text" autocomplete="off" bind:value={confirmText}></label>
    <div class="errline" role="alert">{dlgError}</div>
  {/snippet}
  {#snippet actions()}
    <button type="button" class="btn" onclick={() => (dlg = null)} disabled={busy}>Abbrechen</button>
    <button type="submit" class="btn danger" disabled={busy || sharedPeople == null || confirmText !== 'LÖSCHEN'}>Endgültig löschen</button>
  {/snippet}
</Dialog>
