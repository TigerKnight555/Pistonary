<script>
  import { onMount } from 'svelte';
  import { api } from '../../lib/api.js';
  import { needsPassword, reminderForm, validateReminder } from '../../lib/reminders.js';
  import { fdate } from '../../lib/format.js';
  import { session } from '../../lib/session.svelte.js';

  // onproblem: Der letzte Versand ist gescheitert.
  let { onproblem } = $props();

  let state = $state(null);
  let f = $state(null);
  let preview = $state(null);
  let error = $state('');
  let done = $state('');
  let busy = $state(false);
  const discord = $derived(f?.channel !== 'email');
  const known = $derived(state?.configured && state.channel !== 'email'); // Webhook gespeichert

  function show(s) {
    state = s;
    f = reminderForm(s);
    if (s.error || s.warning) onproblem?.();
  }

  async function run(work) {
    if (busy) return;
    busy = true;
    error = done = '';
    try {
      await work();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  onMount(() => run(async () => show(await api.get('/api/reminders'))));

  function save(e) {
    e.preventDefault();
    error = validateReminder(f, state);
    if (error) return;
    run(async () => {
      show(await api.put('/api/reminders', f));
      preview = null;
      done = 'Gespeichert.';
    });
  }
  const test = () => run(async () => {
    show(await api.post('/api/reminders/test'));
    done = 'Testnachricht gesendet.';
  });
  const look = () => run(async () => {
    preview = (await api.get('/api/reminders/preview')).messages;
  });
  const remove = () => {
    if (!confirm('Keine Erinnerungen mehr senden?')) return;
    run(async () => {
      await api.del('/api/reminders');
      preview = null;
      show(await api.get('/api/reminders'));
    });
  };
</script>

<section class="card">
  <header><h2>Erinnerungen verschicken</h2></header>
  <p class="small muted">Pistonary meldet jede Fälligkeit einmal bei „bald fällig“ und einmal bei „überfällig“.</p>
  {#if f}
    {#if state.error}<div class="errline" role="alert">Abgeschaltet: {state.error}</div>{/if}
    {#if state.warning}<div class="warnline">Letzter Versuch: {state.warning}</div>{/if}
    <form novalidate onsubmit={save}>
      {#if state.mailReady || !discord}
        <div class="seg" style="align-self:flex-start">
          <button type="button" aria-pressed={!discord} onclick={() => (f.channel = 'email')}>E-Mail</button>
          <button type="button" aria-pressed={discord} onclick={() => (f.channel = 'discord')}>Discord</button>
        </div>
      {/if}
      {#if discord}<label class="f">
        <span>Webhook-Adresse</span>
        <input type="password" autocomplete="off" spellcheck="false" bind:value={f.webhookUrl}
          placeholder={known ? `eingerichtet (…${state.hint}), leer lassen zum Behalten` : 'https://discord.com/api/webhooks/…'}>
        <span class="small muted" style="font-weight:400">Erstellst du in Discord unter Kanal bearbeiten, Integrationen, Webhooks.</span>
      </label>
      {:else}<p class="small muted" style="margin:0">Geht an {session.user?.email}, die Adresse deines Kontos.</p>{/if}
      <label class="check"><input type="checkbox" bind:checked={f.maint}>Fällige Wartungen und HU</label>
      <label class="check"><input type="checkbox" bind:checked={f.todos}>Vormerkungen mit Termin</label>
      <label class="check"><input type="checkbox" bind:checked={f.tires}>Reifen (Alter, Profil)</label>
      {#if session.user?.isAdmin}
        <label class="check"><input type="checkbox" bind:checked={f.backup}>Fehlgeschlagene Sicherungen (Server und zweites Ziel)</label>
      {/if}
      {#if discord}<label class="check"><input type="checkbox" bind:checked={f.resetCode}>Passwort vergessen: Code hierher senden</label>
      {#if f.resetCode}
        <p class="warnline" style="margin:0 0 0 26px">Nur mit einem Kanal, den außer dir niemand lesen kann. Mit dem Code lässt sich dein Passwort ändern.</p>
      {/if}{/if}
      {#if needsPassword(f, state)}
        <label class="f" style="max-width:260px"><span class="req">Dein aktuelles Passwort</span><input type="password" autocomplete="current-password" bind:value={f.password}></label>
      {/if}
      <label class="f" style="max-width:260px"><span>Uhrzeit (Zeitzone des Servers: {state.timezone})</span><input type="time" bind:value={f.time}></label>
      <div class="row">
        <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
        {#if state.configured}
          <button type="button" class="btn" onclick={test} disabled={busy}>Testnachricht senden</button>
          <button type="button" class="btn" onclick={look} disabled={busy}>Vorschau</button>
          <button type="button" class="btn danger" onclick={remove} disabled={busy}>Entfernen</button>
        {/if}
      </div>
    </form>
    {#if state.lastSentAt}<p class="small muted">Zuletzt gesendet am {fdate(state.lastSentAt.slice(0, 10))}.</p>{/if}
    {#if preview}
      <div class="label" style="margin-top:10px">Vorschau der nächsten Nachricht</div>
      {#each preview as text}
        <pre>{text}</pre>
      {:else}
        <p class="small muted">Nichts Neues zu melden.</p>
      {/each}
    {/if}
  {/if}
  <div class="small muted" role="status">{done}</div>
  <div class="errline" role="alert">{error}</div>
</section>

<style>
  form { display: flex; flex-direction: column; gap: 10px; }
  pre {
    white-space: pre-wrap; overflow-wrap: anywhere; background: var(--surface-2); border: 1px solid var(--line);
    border-radius: 8px; padding: 10px; font-size: .85rem; margin: 6px 0;
  }
</style>
