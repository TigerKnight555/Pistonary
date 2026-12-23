<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { LOGO } from '../lib/icons.js';

  let { onLogin, notice = '' } = $props();

  let tab = $state('in');
  let name = $state('');
  let email = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);
  let allowSignup = $state(false);

  onMount(async () => {
    try {
      allowSignup = (await api.get('/api/auth/config')).allowSignup;
    } catch {
      allowSignup = false;
    }
  });

  async function submit(e) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      const user = tab === 'reg'
        ? await api.post('/api/auth/register', { name, email, password })
        : await api.post('/api/auth/login', { email, password });
      onLogin(user);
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
    {#if allowSignup}
      <div class="tabs" role="tablist">
        <button role="tab" aria-selected={tab === 'in'} onclick={() => { tab = 'in'; error = ''; }}>Anmelden</button>
        <button role="tab" aria-selected={tab === 'reg'} onclick={() => { tab = 'reg'; error = ''; }}>Registrieren</button>
      </div>
    {/if}
    {#if notice}<p class="warnline" role="status">{notice}</p>{/if}
    <form class="fgrid" style="grid-template-columns:1fr" novalidate onsubmit={submit}>
      {#if tab === 'reg'}
        <label class="f"><span class="req">Name</span><input bind:value={name} type="text" autocomplete="name"></label>
      {/if}
      <label class="f"><span class="req">E-Mail</span><input bind:value={email} type="email" autocomplete="username"></label>
      <label class="f">
        <span class="req">Passwort</span>
        <input bind:value={password} type="password" autocomplete={tab === 'reg' ? 'new-password' : 'current-password'}>
        {#if tab === 'reg'}<span class="small muted" style="font-weight:400">Mindestens 8 Zeichen</span>{/if}
      </label>
      <div class="errline">{error}</div>
      <button class="btn primary" type="submit" disabled={busy}>{tab === 'reg' ? 'Konto anlegen' : 'Anmelden'}</button>
    </form>
  </div>
</div>
