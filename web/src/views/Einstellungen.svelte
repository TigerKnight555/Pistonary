<script>
  import { session, patchSettings } from '../lib/session.svelte.js';
  import { go } from '../lib/router.svelte.js';
  import { kmToOdo, odoToKm, parseDecimal } from '../lib/format.js';
  import { soonKmInput } from '../lib/settings.js';
  import PageHead from '../components/PageHead.svelte';
  import Group from '../components/Group.svelte';
  import Farben from './einstellungen/Farben.svelte';
  import Konto from './einstellungen/Konto.svelte';
  import Erinnerungen from './einstellungen/Erinnerungen.svelte';
  import Kalender from './einstellungen/Kalender.svelte';
  import HandyApp from './einstellungen/HandyApp.svelte';

  let { onLogout } = $props();

  const VIEW_LABELS = {
    cons: 'Verbrauch (L/100 km)', cost: 'Kosten je 100 km', ppl: 'Literpreis', mileage: 'Kilometerstand',
    price: 'Tankbetrag', amount: 'Menge',
  };
  const TYPE_LABELS = { line: 'Linie', bar: 'Balken' };

  const s = $derived(session.settings);
  const unit = $derived(s.unit);
  let error = $state('');
  let remind = $state(false); // klappt bei einem Problem mit Discord von selbst auf

  async function save(patch) {
    error = '';
    try {
      await patchSettings(patch);
    } catch (e) {
      error = e.message;
    }
  }

  // Mindestens ein Eintrag bleibt angehakt.
  function toggle(key, value, e) {
    const list = e.currentTarget.checked ? [...s[key], value] : s[key].filter(x => x !== value);
    if (!list.length) e.currentTarget.checked = true;
    else save({ [key]: list });
  }

  function days(e) {
    const v = parseDecimal(e.currentTarget.value);
    if (v != null) save({ soonDays: Math.round(v) });
  }
  function distance(e) {
    const v = parseDecimal(e.currentTarget.value);
    if (v != null && v !== soonKmInput(s.soonKm, unit)) save({ soonKm: Math.round(odoToKm(v, unit)) });
  }
</script>

<PageHead title="Einstellungen" />
{#if error}<div class="errline" role="alert">{error}</div>{/if}

{#if session.user.isAdmin}
  <div class="only-narrow"><button type="button" class="btn" onclick={() => go('/system')}>System (Version, Benutzer, Sicherung)</button></div>
{/if}

<Group title="Aussehen" hint="Hell oder dunkel, Farben">
  <section class="card">
    <header><h2>Darstellung</h2></header>
    <div class="seg">
      {#each [['system', 'Wie System'], ['light', 'Hell'], ['dark', 'Dunkel']] as [k, l]}
        <button type="button" aria-pressed={s.theme === k} onclick={() => save({ theme: k })}>{l}</button>
      {/each}
    </div>
  </section>
  <Farben {save} />
</Group>

<Group title="Fahrzeuge und Statistik" hint="Einheit für neue Fahrzeuge, Diagramme im Tankbuch">
  <section class="card">
    <header><h2>Einheit für neue Fahrzeuge</h2></header>
    <div class="seg">
      <button type="button" aria-pressed={unit === 'km'} onclick={() => save({ unit: 'km' })}>Kilometer</button>
      <button type="button" aria-pressed={unit === 'mi'} onclick={() => save({ unit: 'mi' })}>Meilen</button>
    </div>
    <p class="small muted">Vorgabe für den Tacho beim Anlegen eines Fahrzeugs. Bestehende Fahrzeuge behalten ihre Einheit (änderbar beim jeweiligen Fahrzeug).</p>
  </section>
  <section class="card">
    <header><h2>Statistik-Optionen</h2></header>
    <div class="fgrid">
      <div>
        <div class="label" style="margin-bottom:6px">Ansichten</div>
        {#each Object.entries(VIEW_LABELS) as [k, l]}
          <label class="check"><input type="checkbox" checked={s.chartViews.includes(k)} onchange={e => toggle('chartViews', k, e)}>{l}</label>
        {/each}
      </div>
      <div>
        <div class="label" style="margin-bottom:6px">Diagrammtypen</div>
        {#each Object.entries(TYPE_LABELS) as [k, l]}
          <label class="check"><input type="checkbox" checked={s.chartTypes.includes(k)} onchange={e => toggle('chartTypes', k, e)}>{l}</label>
        {/each}
      </div>
    </div>
    <p class="small muted">Gilt für die Diagramme im Tankbuch. Mindestens eine Ansicht und ein Typ bleiben aktiv.</p>
  </section>
</Group>

<Group title="Erinnerungen" hint="Ab wann etwas bald fällig ist, E-Mail oder Discord" bind:open={remind}>
  <section class="card">
    <header><h2>Wartungs-Erinnerung</h2></header>
    <p class="small muted">Ab wann eine Wartung oder Vormerkung als „bald fällig“ gilt.</p>
    <div class="fgrid" style="max-width:480px">
      <label class="f"><span>Tage vorher (0 bis 365)</span><input type="number" min="0" max="365" value={s.soonDays} onchange={days}></label>
      <label class="f"><span>{unit === 'mi' ? 'Meilen' : 'km'} vorher (bis {Math.floor(kmToOdo(20000, unit))})</span><input type="number" min="0" step="100" value={soonKmInput(s.soonKm, unit)} onchange={distance}></label>
    </div>
  </section>
  <Erinnerungen onproblem={() => (remind = true)} />
</Group>

<Group title="Kalender" hint="Termine auf Handy oder PC abonnieren">
  <Kalender />
</Group>

<Group title="Handy-App und Daten" hint="Zum Startbildschirm hinzufügen, Daten exportieren">
  <HandyApp />
  <section class="card">
    <header><h2>Daten</h2></header>
    <p class="small muted">Alle eigenen Daten samt Einstellungen als JSON-Datei (ohne Bilder). Tankungen als CSV gibt es im Tankbuch.</p>
    <a class="btn" href="/api/export" download>Meine Daten exportieren</a>
  </section>
</Group>

<Group title="Konto" hint="Name, E-Mail, Passwort, Abmelden">
  <Konto {onLogout} />
</Group>
