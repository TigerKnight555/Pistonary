<script>
  import { onMount } from 'svelte';
  import { api } from '../../lib/api.js';
  import { dateTime, fileSize } from '../../lib/backup.js';
  import BackupSettings from './BackupSettings.svelte';
  import BackupList from './BackupList.svelte';
  import RestoreSection from './RestoreSection.svelte';

  let s = $state(null);
  let error = $state('');
  let busy = $state(false);
  let restore = $state(null);

  async function load(request = () => api.get('/api/system/backup')) {
    error = '';
    try {
      s = (await request()) ?? (await api.get('/api/system/backup'));
    } catch (e) {
      error = e.message;
    }
  }

  onMount(() => load());

  async function run() {
    busy = true;
    await load(() => api.post('/api/system/backup/run'));
    busy = false;
  }
</script>

<section class="card">
  <header><h2>Sicherung</h2></header>
  {#if error}<p class="errline" role="alert">{error}</p>{/if}
  {#if s}
    {#if s.restore}
      <p class={s.restore.ok ? 'small muted' : 'errline'}>{dateTime(s.restore.at)}: {s.restore.message}</p>
    {/if}
    <dl class="kv" style="max-width:420px">
      <dt>Letzte erfolgreiche Sicherung</dt>
      <dd>{dateTime(s.lastSuccess)}{s.lastSuccess && s.lastSize ? ` (${fileSize(s.lastSize)})` : ''}</dd>
      <dt>Nächster Lauf</dt>
      <dd>{s.enabled ? dateTime(s.nextRun) : 'abgeschaltet'}</dd>
    </dl>
    {#if s.lastError}<p class="errline">Sicherung vom {dateTime(s.lastAttempt)} fehlgeschlagen: {s.lastError}</p>{/if}
    {#if s.lastWarning}<p class="banner">{s.lastWarning}</p>{/if}
    {#if s.secondError}<p class="errline">Die Kopie ins zweite Ziel ist fehlgeschlagen: {s.secondError}</p>{/if}
    <p class="small muted">
      Eine heruntergeladene Sicherung enthält die Daten aller Benutzer samt Passwort-Hashes; sicher aufbewahren.
      {#if s.secondTarget}
        Jede Sicherung wird zusätzlich ins zweite Ziel kopiert.
      {:else}
        Eine Kopie außerhalb dieses Servers ist empfehlenswert (herunterladen oder zweites Ziel, siehe README).
      {/if}
    </p>
    <div class="row">
      <button type="button" class="btn primary" onclick={run} disabled={busy || s.running}>
        {busy || s.running ? 'Sicherung läuft …' : 'Jetzt sichern'}
      </button>
    </div>

    <BackupSettings settings={s} onsave={set => load(() => api.put('/api/system/backup/settings', set))} />
    <BackupList
      files={s.files}
      onrestore={file => (restore = { file })}
      ondelete={file => load(() => api.del(`/api/system/backup/files/${file}`))}
    />
    <RestoreSection selected={restore} />
  {/if}
</section>
