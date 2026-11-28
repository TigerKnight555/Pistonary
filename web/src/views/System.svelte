<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { waitForVersion } from '../lib/update.js';
  import PageHead from '../components/PageHead.svelte';

  let s = $state(null);
  let error = $state('');
  let busy = $state(false);
  let updating = $state('');

  const fdate = iso => (iso ? new Date(iso).toLocaleString('de-DE') : '–');

  onMount(async () => {
    try {
      s = await api.get('/api/system/update');
    } catch (e) {
      error = e.message;
    }
  });

  async function check() {
    busy = true;
    error = '';
    try {
      s = await api.post('/api/system/update/check');
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  async function update() {
    const tag = s.latest.tag;
    if (!confirm(`Pistonary auf ${tag} aktualisieren?\nVorher wird die Datenbank gesichert. Während des Neustarts ist Pistonary kurz nicht erreichbar.`)) return;
    busy = true;
    error = '';
    try {
      await api.post('/api/system/update', { tag });
      updating = tag;
      await waitForVersion(async () => (await api.get('/api/system/version')).version, s.current);
      location.reload();
    } catch (e) {
      error = e.message;
      updating = '';
    } finally {
      busy = false;
    }
  }
</script>

<PageHead title="System" sub="Version und Updates" />
{#if error}<div class="errline">{error}</div>{/if}

{#if s}
  <section class="card">
    <header><h2>Version</h2></header>
    <dl class="kv" style="max-width:420px">
      <dt>Installiert</dt><dd>{s.current}</dd>
      <dt>Neueste Version</dt><dd>{s.latest ? s.latest.tag : '–'}</dd>
      <dt>Zuletzt geprüft</dt><dd>{fdate(s.checkedAt)}</dd>
    </dl>
    {#if s.error}<p class="errline">Prüfung fehlgeschlagen: {s.error}</p>{/if}

    {#if updating}
      <div class="banner">Update auf {updating} läuft. Pistonary wird neu gebaut und startet gleich neu; die Seite lädt dann von selbst.</div>
    {:else if s.newer}
      <p><strong>Version {s.latest.tag} ist verfügbar.</strong></p>
      {#if !s.enabled}
        <p class="small muted">Selbst-Update ist auf diesem Server nicht eingerichtet. Host-Watcher installieren: siehe README, Abschnitt „Update per Knopf".</p>
      {/if}
    {:else if s.latest}
      <p class="muted">Pistonary ist aktuell.</p>
    {/if}

    <div class="row">
      <button class="btn" type="button" onclick={check} disabled={busy || !!updating}>Jetzt prüfen</button>
      {#if s.newer && !updating}
        <button class="btn primary" type="button" onclick={update} disabled={busy || !s.enabled}>Auf {s.latest.tag} aktualisieren</button>
      {/if}
    </div>
  </section>

  {#if s.newer && s.latest.notes}
    <section class="card">
      <header><h2>Neu in {s.latest.tag}</h2>{#if s.latest.url}<a class="small" href={s.latest.url} target="_blank" rel="noopener noreferrer">auf GitHub</a>{/if}</header>
      <p style="white-space:pre-wrap;margin:0">{s.latest.notes}</p>
    </section>
  {/if}
{/if}
