<script>
  import { onMount } from 'svelte';
  import { api } from '../../lib/api.js';
  import { session } from '../../lib/session.svelte.js';
  import { createdDate, carCount } from '../../lib/settings.js';
  import Dialog from '../../components/Dialog.svelte';
  import { userShareText } from '../../lib/share.js';

  let data = $state(null);
  let error = $state('');
  let busy = $state(false);

  // null oder { kind: 'new' | 'password' | 'delete', user }
  let dlg = $state(null);
  let dlgError = $state('');
  let form = $state({ name: '', email: '', password: '', confirm: '' });
  // Vorläufige Passwörter gibt man weiter: auf Wunsch lesbar, gegen Tippfehler.
  let show = $state(false);

  async function load() {
    try {
      data = await api.get('/api/system/users');
    } catch (e) {
      error = e.message;
    }
  }
  onMount(load);

  async function run(work) {
    if (busy) return;
    busy = true;
    error = dlgError = '';
    try {
      await work();
      dlg = null;
    } catch (e) {
      if (dlg) dlgError = e.message;
      else error = e.message;
    }
    await load();
    busy = false;
  }

  function open(kind, user = null) {
    form = { name: '', email: '', password: '', confirm: '' };
    dlgError = '';
    show = false;
    dlg = { kind, user };
  }

  function setAdmin(u, isAdmin) {
    const self = u.id === session.user.id;
    if (self && !confirm('Dir selbst die Admin-Rechte entziehen?')) return;
    run(async () => {
      await api.patch(`/api/system/users/${u.id}`, { isAdmin });
      if (self) session.user = await api.get('/api/auth/me');
    });
  }

  const setRegistration = open => run(() => api.put('/api/system/registration', { open }));

  function submit() {
    const { kind, user } = dlg;
    run(() => {
      if (kind === 'new') return api.post('/api/system/users', { name: form.name, email: form.email, password: form.password });
      if (kind === 'password') return api.put(`/api/system/users/${user.id}/password`, { password: form.password });
      return api.del(`/api/system/users/${user.id}`, { confirm: form.confirm });
    });
  }

  const TITLES = { new: 'Benutzer anlegen', password: 'Passwort zurücksetzen', delete: 'Benutzer löschen' };
</script>

<section class="card">
  <header><h2>Benutzer</h2><button type="button" class="btn small" onclick={() => open('new')}>+ Benutzer anlegen</button></header>
  {#if error}<div class="errline" role="alert">{error}</div>{/if}
  {#if !data}
    {#if !error}<p class="muted">Wird geladen …</p>{/if}
  {:else}
    <label class="check">
      <input type="checkbox" checked={data.registration.open} disabled={busy || data.registration.locked}
        onchange={e => setRegistration(e.currentTarget.checked)}>
      Registrierung auf der Anmeldeseite erlauben
    </label>
    {#if data.registration.locked}
      <p class="small muted">Auf dem Server per PISTONARY_ALLOW_SIGNUP gesperrt.</p>
    {/if}
    <div class="swl" style="margin-top:12px">
      {#each data.users as u (u.id)}
        <div class="user">
          <div class="who">
            <strong>{u.name}</strong> {#if u.isAdmin}<span class="chip">Admin</span>{/if}
            {#if u.mustChangePassword}<span class="chip none">Passwort vorläufig</span>{/if}
            {#if u.resetRequested}<span class="chip soon">Passwort vergessen</span>{/if}
            <div class="small muted">{u.email} · seit {createdDate(u.createdAt)} · {carCount(u.cars)}</div>
          </div>
          <div class="row">
            <button type="button" class="btn small" disabled={busy} onclick={() => setAdmin(u, !u.isAdmin)}>{u.isAdmin ? 'Admin entziehen' : 'Zum Admin machen'}</button>
            {#if u.id !== session.user.id}
              <button type="button" class="btn small" class:primary={u.resetRequested} disabled={busy} onclick={() => open('password', u)}>Passwort zurücksetzen</button>
              <button type="button" class="btn small danger" disabled={busy} onclick={() => open('delete', u)}>Löschen</button>
            {/if}
          </div>
        </div>
      {/each}
    </div>
  {/if}
</section>

<Dialog open={dlg !== null} title={TITLES[dlg?.kind] ?? ''} onsubmit={submit} onclose={() => (dlg = null)} locked={busy}>
  {#snippet children()}
    {#if dlg?.kind === 'new'}
      <label class="f"><span class="req">Name</span><input type="text" autocomplete="off" bind:value={form.name}></label>
      <label class="f"><span class="req">E-Mail</span><input type="email" autocomplete="off" bind:value={form.email}></label>
    {/if}
    {#if dlg?.kind === 'new' || dlg?.kind === 'password'}
      {#if dlg.user}<p style="margin:0">{dlg.user.name} ({dlg.user.email}) wird auf allen Geräten abgemeldet.</p>{/if}
      <label class="f">
        <span class="req">Vorläufiges Passwort</span><input type={show ? 'text' : 'password'} autocomplete="new-password" autocapitalize="off" spellcheck="false" value={form.password} oninput={e => (form.password = e.currentTarget.value)}>
        <span class="small muted" style="font-weight:400">Mindestens 8 Zeichen. Muss bei der nächsten Anmeldung geändert werden.</span>
      </label>
      <label class="check"><input type="checkbox" bind:checked={show}> Passwort anzeigen</label>
    {:else if dlg?.kind === 'delete'}
      <p style="margin:0">{dlg.user.name} und {carCount(dlg.user.cars)} samt allen Einträgen, Bildern und Belegen werden endgültig gelöscht.{userShareText(dlg.user.name, dlg.user.sharedWith)}</p>
      <label class="f"><span class="req">Zur Bestätigung {dlg.user.email} eintippen</span><input type="text" autocomplete="off" bind:value={form.confirm}></label>
    {/if}
    <div class="errline" role="alert">{dlgError}</div>
  {/snippet}
  {#snippet actions()}
    <button type="button" class="btn" onclick={() => (dlg = null)} disabled={busy}>Abbrechen</button>
    <button type="submit" class="btn {dlg?.kind === 'delete' ? 'danger' : 'primary'}" disabled={busy}>{dlg?.kind === 'delete' ? 'Endgültig löschen' : 'Speichern'}</button>
  {/snippet}
</Dialog>

<style>
  .user { display: flex; flex-wrap: wrap; gap: 8px; justify-content: space-between; align-items: center; border-bottom: 1px solid var(--line); padding-bottom: 8px; }
  .who { min-width: 0; overflow-wrap: anywhere; }
</style>
