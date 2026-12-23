<script>
  import { onMount } from 'svelte';
  import { api } from '../../lib/api.js';
  import { copyText } from '../../lib/clipboard.js';
  import { feedUrl } from '../../lib/reminders.js';

  let active = $state(null);
  let url = $state(''); // nur direkt nach dem Erzeugen bekannt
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

  onMount(() => run(async () => {
    active = (await api.get('/api/calendar')).active;
  }));

  function create() {
    if (active && !confirm('Neue Adresse erzeugen? Die bisherige funktioniert dann nicht mehr.')) return;
    run(async () => {
      const { token } = await api.post('/api/calendar');
      url = feedUrl(location.origin, token);
      active = true;
    });
  }
  function remove() {
    if (!confirm('Den Kalender-Feed abschalten?')) return;
    run(async () => {
      await api.del('/api/calendar');
      url = '';
      active = false;
    });
  }
  const copy = () => run(async () => {
    await copyText(url);
    done = 'Adresse kopiert.';
  });
</script>

<section class="card">
  <header><h2>Kalender-Abo</h2></header>
  <p class="small muted">Fällige Wartungen, HU und Vormerkungen mit Termin als Kalender (iCal) für Handy oder PC, ohne Preise, FIN und Kennzeichen.</p>
  <p class="warnline">Jeder, der die Adresse kennt, kann den Kalender ohne Anmeldung lesen. Gib sie nicht weiter. Ein neues Passwort schaltet sie ab.</p>
  {#if url}
    <label class="f"><span>Deine Adresse (wird nur jetzt angezeigt)</span><input type="text" readonly value={url} onfocus={e => e.currentTarget.select()}></label>
  {:else if active}
    <p class="small">Der Feed ist eingerichtet. Die Adresse lässt sich nicht erneut anzeigen.</p>
  {/if}
  {#if active != null}
    <div class="row">
      {#if url}<button type="button" class="btn primary" onclick={copy} disabled={busy}>Adresse kopieren</button>{/if}
      <button type="button" class="btn" onclick={create} disabled={busy}>{active ? 'Neue Adresse erzeugen' : 'Adresse erzeugen'}</button>
      {#if active}<button type="button" class="btn danger" onclick={remove} disabled={busy}>Abschalten</button>{/if}
    </div>
  {/if}
  <div class="small muted" role="status">{done}</div>
  <div class="errline" role="alert">{error}</div>
</section>
