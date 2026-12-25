<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { LOGO } from '../lib/icons.js';

  let { onLogin, notice = '' } = $props();

  let tab = $state('in'); // 'in' | 'reg' | 'forgot' | 'code'
  let name = $state('');
  let email = $state('');
  let password = $state('');
  let code = $state('');
  let error = $state('');
  let busy = $state(false);
  let allowSignup = $state(false);
  let mail = $state(false); // Codes kommen per E-Mail

  onMount(async () => {
    try {
      ({ allowSignup, mail = false } = await api.get('/api/auth/config'));
    } catch {
      allowSignup = false;
    }
  });

  function show(t) {
    tab = t;
    error = password = code = '';
  }

  async function submit(e) {
    e.preventDefault();
    error = '';
    busy = true;
    try {
      if (tab === 'forgot') {
        await api.post('/api/auth/forgot', { email });
        show('code');
        return;
      }
      if (tab === 'code') {
        onLogin(await api.post('/api/auth/reset', { email, code, password }));
        return;
      }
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

  const BUTTONS = { in: 'Anmelden', reg: 'Konto anlegen', forgot: 'Weiter', code: 'Passwort setzen' };
</script>

<div class="login">
  <div class="card">
    <div class="brandmark" style="padding:0">{@html LOGO}<span>Pistonary</span></div>
    {#if tab === 'forgot' || tab === 'code'}
      <h2>{tab === 'forgot' ? 'Passwort vergessen' : 'Neues Passwort'}</h2>
    {:else if allowSignup}
      <div class="tabs" role="tablist">
        <button role="tab" aria-selected={tab === 'in'} onclick={() => show('in')}>Anmelden</button>
        <button role="tab" aria-selected={tab === 'reg'} onclick={() => show('reg')}>Registrieren</button>
      </div>
    {/if}
    {#if notice}<p class="warnline" role="status">{notice}</p>{/if}
    {#if tab === 'code'}
      <p class="small" style="margin:0" role="status">Gibt es dieses Konto, geht es so weiter:</p>
      <ul class="small muted" style="margin:0;padding-left:18px">
        {#if mail}
          <li>Du bekommst gleich einen Code per E-Mail. Schau auch im Spam-Ordner nach.</li>
          <li>Kommt nichts an, bitte einen Admin um ein vorläufiges Passwort. Damit meldest du dich ganz normal an.</li>
        {:else}
          <li>Hast du den Code über Discord eingeschaltet, kommt er gleich dort an.</li>
          <li>Sonst sieht ein Admin deine Anfrage und gibt dir ein vorläufiges Passwort. Damit meldest du dich ganz normal an.</li>
        {/if}
      </ul>
    {/if}
    <form class="fgrid" style="grid-template-columns:1fr" novalidate onsubmit={submit}>
      {#if tab === 'reg'}
        <label class="f"><span class="req">Name</span><input bind:value={name} type="text" autocomplete="name"></label>
      {/if}
      <label class="f"><span class="req">E-Mail</span><input bind:value={email} type="email" autocomplete="username" readonly={tab === 'code'}></label>
      {#if tab === 'code'}
        <label class="f"><span class="req">Code</span><input bind:value={code} type="text" autocomplete="one-time-code" autocapitalize="characters" spellcheck="false" maxlength="20"></label>
      {/if}
      {#if tab !== 'forgot'}
        <label class="f">
          <span class="req">{tab === 'code' ? 'Neues Passwort' : 'Passwort'}</span>
          <input bind:value={password} type="password" autocomplete={tab === 'in' ? 'current-password' : 'new-password'}>
          {#if tab !== 'in'}<span class="small muted" style="font-weight:400">Mindestens 8 Zeichen</span>{/if}
        </label>
      {/if}
      <div class="errline">{error}</div>
      <button class="btn primary" type="submit" disabled={busy}>{BUTTONS[tab]}</button>
    </form>
    {#if tab === 'in' || tab === 'reg'}
      <button type="button" class="linkbtn" onclick={() => show('forgot')}>Passwort vergessen?</button>
    {:else}
      <details class="small muted">
        <summary>Du bist der einzige Admin und hast keinen Code?</summary>
        <p style="margin:6px 0 0">Dann setzt du das Passwort auf dem Server, im Ordner von Pistonary: <code>docker compose exec pistonary pistonary reset-password deine@e-mail</code></p>
      </details>
      <button type="button" class="linkbtn" onclick={() => show('in')}>Zurück zur Anmeldung</button>
    {/if}
  </div>
</div>
