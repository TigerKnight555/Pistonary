<script>
  // Postfach, über das Pistonary Codes für vergessene Passwörter verschickt.
  import { onMount } from 'svelte';
  import { api } from '../../lib/api.js';
  import { session } from '../../lib/session.svelte.js';

  let state = $state(null);
  let f = $state(null); // Formular, null = zugeklappt
  let error = $state('');
  let done = $state('');
  let busy = $state(false);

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
  onMount(() => run(async () => (state = await api.get('/api/system/mail'))));

  function edit() {
    error = done = '';
    f = { host: state.host, port: state.port, tls: state.tls, username: state.username, password: '', from: state.from, confirm: '' };
  }
  // Der übliche Port gehört zur Verschlüsselung.
  function setTls(tls) {
    if (f.port === (f.tls ? 465 : 587)) f.port = tls ? 465 : 587;
    f.tls = tls;
  }
  function save(e) {
    e.preventDefault();
    run(async () => {
      state = await api.put('/api/system/mail', { ...f, port: Math.round(Number(f.port)) || 0 });
      f = null;
      done = 'Gespeichert. Prüfe jetzt mit einer Testmail, ob alles klappt.';
    });
  }
  const test = () => run(async () => {
    const { to } = await api.post('/api/system/mail/test', {});
    state.lastError = '';
    done = `Testmail an ${to} verschickt. Schau auch im Spam-Ordner nach.`;
  });
  function remove() {
    if (!confirm('E-Mail-Versand abschalten und die Zugangsdaten löschen?')) return;
    run(async () => {
      await api.del('/api/system/mail');
      state = await api.get('/api/system/mail');
    });
  }
</script>

<section class="card">
  <header>
    <div>
      <h2>E-Mail-Versand</h2>
      <div class="small muted">{state?.configured ? `Verschickt als ${state.from}` : 'Für Codes bei „Passwort vergessen“'}</div>
    </div>
    {#if state && !f}<button type="button" class="btn small" onclick={edit} disabled={busy}>{state.configured ? 'Ändern' : 'Einrichten'}</button>{/if}
  </header>
  {#if state?.lastError && !f && !error}<div class="errline">Letzter Versand fehlgeschlagen: {state.lastError}</div>{/if}
  {#if f}
    <form class="editing" novalidate onsubmit={save}>
      <p class="small muted" style="margin:0">Pistonary verschickt über ein vorhandenes Postfach. Die Angaben stehen in der Hilfe deines Anbieters unter SMTP. Nimm am besten ein eigenes Postfach: Die Zugangsdaten liegen auf dem Server und in den Sicherungen.</p>
      <label class="f"><span class="req">Mailserver</span><input type="text" inputmode="url" autocapitalize="off" spellcheck="false" placeholder="z. B. smtp.example.org" bind:value={f.host}></label>
      <div class="pair">
        <label class="f">
          <span>Verschlüsselung</span>
          <select value={f.tls ? 'tls' : 'starttls'} onchange={e => setTls(e.currentTarget.value === 'tls')}>
            <option value="starttls">STARTTLS</option><option value="tls">SSL/TLS</option>
          </select>
        </label>
        <label class="f"><span class="req">Port</span><input type="number" min="1" max="65535" inputmode="numeric" bind:value={f.port}></label>
      </div>
      <label class="f"><span>Benutzername</span><input type="text" autocomplete="off" autocapitalize="off" spellcheck="false" bind:value={f.username}></label>
      <label class="f"><span>Passwort des Postfachs (oft ein App-Passwort)</span><input type="password" autocomplete="new-password" placeholder={state.hasPassword ? 'gespeichert, leer lassen zum Behalten' : ''} bind:value={f.password}></label>
      <label class="f"><span class="req">Absender-Adresse</span><input type="email" autocomplete="off" placeholder="z. B. pistonary@example.org" bind:value={f.from}></label>
      <label class="f"><span class="req">Dein Pistonary-Passwort (zur Bestätigung)</span><input type="password" autocomplete="current-password" bind:value={f.confirm}></label>
      <div class="row">
        <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
        <button type="button" class="btn" onclick={() => { f = null; error = ''; }} disabled={busy}>Abbrechen</button>
      </div>
    </form>
  {:else if state?.configured}
    <div class="row">
      <button type="button" class="btn" onclick={test} disabled={busy}>{busy ? 'Einen Moment …' : `Testmail an ${session.user.email}`}</button>
      <button type="button" class="btn danger" onclick={remove} disabled={busy}>Abschalten</button>
    </div>
  {/if}
  {#if done}<p class="small" role="status" style="margin:10px 0 0">{done}</p>{/if}
  {#if error}<div class="errline" role="alert" style="margin-top:8px">{error}</div>{/if}
</section>

<style>
  form { display: flex; flex-direction: column; gap: 12px; max-width: 520px; }
  .btn { overflow-wrap: anywhere; text-align: left; }
</style>
