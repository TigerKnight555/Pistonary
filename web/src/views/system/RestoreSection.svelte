<script>
  import { tick, untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { confirmRestore, dateTime } from '../../lib/backup.js';
  import { waitForVersion } from '../../lib/update.js';

  // selected = { file } aus der Liste; jede Auswahl ist ein neues Objekt.
  let { selected } = $props();

  const WORD = 'WIEDERHERSTELLEN';

  let el = $state(null);
  let found = $state(null); // { token, preview }
  let word = $state('');
  let error = $state('');
  let busy = $state('');
  let waiting = $state(false);

  async function check(request, label) {
    found = null;
    word = '';
    error = '';
    busy = label;
    await tick();
    el?.scrollIntoView({ block: 'nearest' });
    try {
      found = await request();
    } catch (e) {
      error = e.message;
    } finally {
      busy = '';
    }
  }

  $effect(() => {
    const file = selected?.file;
    if (file) untrack(() => check(() => api.post('/api/system/backup/restore/check', { file }), 'Sicherung wird geprüft …'));
  });

  function upload(e) {
    const file = e.currentTarget.files[0];
    e.currentTarget.value = '';
    if (file) check(() => api.uploadZip('/api/system/backup/restore/upload', file), 'Sicherung wird hochgeladen und geprüft …');
  }

  async function cancel() {
    const { token } = found;
    found = null;
    try {
      await api.post('/api/system/backup/restore/cancel', { token });
    } catch (e) {
      error = e.message;
    }
  }

  async function restore(e) {
    e.preventDefault();
    if (word !== WORD) return;
    error = '';
    busy = 'Der jetzige Stand wird gesichert …';
    const instance = async () => (await api.get('/api/system/instance')).instance;
    try {
      const before = await instance();
      const sure = await confirmRestore(() =>
        api.post('/api/system/backup/restore/confirm', { token: found.token, confirm: word }));
      waiting = true;
      await waitForVersion(instance, before, {
        timeoutMessage: sure
          ? 'Pistonary ist noch nicht wieder erreichbar. Bitte den Container auf dem Server prüfen (docker compose logs pistonary).'
          : 'Die Antwort des Servers ging verloren und er ist seitdem nicht neu gestartet. Vermutlich wurde nichts wiederhergestellt; bitte die Seite neu laden und das Protokoll prüfen (docker compose logs pistonary).',
      });
      // Nach dem Neustart sind alle Sitzungen weg: die Seite zeigt die Anmeldung.
      location.reload();
    } catch (err) {
      error = err.message;
      waiting = false;
    } finally {
      busy = '';
    }
  }
</script>

<div class="restore" bind:this={el}>
  <h3>Wiederherstellen</h3>
  {#if waiting}
    <div class="banner" role="status">
      Die Sicherung wird eingespielt, Pistonary startet neu. Die Seite lädt dann von selbst; bitte danach neu anmelden.
    </div>
  {:else}
    <p class="small muted">Oben eine Sicherung wählen oder eine Datei hochladen. Vor dem Bestätigen wird nichts verändert.</p>
    <label class="f"><span>Sicherung hochladen (.zip)</span><input type="file" accept=".zip,application/zip" onchange={upload} disabled={!!busy}></label>
    {#if busy}<p class="muted" role="status">{busy}</p>{/if}
    {#if found}
      {@const p = found.preview}
      <form onsubmit={restore}>
        <dl class="kv" style="max-width:320px">
          <dt>Stand vom</dt><dd>{dateTime(p.createdAt)}</dd>
          <dt>Version</dt><dd>{p.appVersion}</dd>
          <dt>Benutzer</dt><dd>{p.counts.users}</dd>
          <dt>Fahrzeuge</dt><dd>{p.counts.cars}</dd>
          <dt>Tankungen</dt><dd>{p.counts.refuelings}</dd>
          <dt>Wartungen</dt><dd>{p.counts.maintenance}</dd>
          <dt>Bilder und Belege</dt><dd>{p.counts.images}</dd>
        </dl>
        {#if p.missingImages}<p class="banner">In dieser Sicherung fehlen {p.missingImages} Bild(er).</p>{/if}
        <p>
          Alle jetzigen Daten werden durch diesen Stand ersetzt und alle Benutzer abgemeldet.
          Vorher wird der jetzige Stand gesichert.
        </p>
        <label class="f"><span>Zur Bestätigung {WORD} eingeben</span><input type="text" autocomplete="off" spellcheck="false" bind:value={word}></label>
        <div class="row">
          <button type="submit" class="btn danger" disabled={word !== WORD || !!busy}>Jetzt wiederherstellen</button>
          <button type="button" class="btn" onclick={cancel} disabled={!!busy}>Abbrechen</button>
        </div>
      </form>
    {/if}
  {/if}
  {#if error}<p class="errline" role="alert">{error}</p>{/if}
</div>

<style>
  .restore, form { display: flex; flex-direction: column; gap: 10px; }
  .restore { margin-top: 20px; }
</style>
