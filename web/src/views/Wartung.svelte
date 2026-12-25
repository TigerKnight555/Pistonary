<script>
  import { api } from '../lib/api.js';
  import { go } from '../lib/router.svelte.js';
  import { eur } from '../lib/format.js';
  import { dist } from '../lib/maint.js';
  import { store } from '../lib/storage.js';
  import { carSelection } from '../lib/carSelection.svelte.js';
  import { resource } from '../lib/resource.svelte.js';
  import { quick } from '../lib/quick.svelte.js';
  import PageHead from '../components/PageHead.svelte';
  import MaintList from './maint/MaintList.svelte';
  import MaintHistory from './maint/MaintHistory.svelte';
  import VisitDialog from './maint/VisitDialog.svelte';
  import TypesDialog from './maint/TypesDialog.svelte';
  import IntervalsDialog from './maint/IntervalsDialog.svelte';

  const VIEW_KEY = 'pistonary.wartung.view';
  const UNIT_KEY = 'pistonary.wartung.unit.'; // + Fahrzeug-ID

  const sel = carSelection('wartung');
  const car = $derived(sel.car);
  const carUnit = $derived(car?.odoUnit === 'mi' ? 'mi' : 'km');
  // Nur die Anzeige dieser Seite; '' = wie der Tacho. Dialoge folgen dem Fahrzeug.
  let picked = $state('');
  const unit = $derived(picked || carUnit);

  let overview = $state(null);
  let error = $state('');
  let view = $state(store.get(VIEW_KEY) === 'history' ? 'history' : 'cards');
  let typeFilter = $state(null); // Art im Verlauf
  // null | { kind: 'visit', visit, preTypeId } | { kind: 'types' } | { kind: 'intervals' }
  let dlg = $state(null);
  // Termin gespeichert, Übersicht noch veraltet: Erfassen und Bearbeiten sperren.
  let stale = $state(false);

  // Fahrzeugwechsel: nichts vom alten Fahrzeug stehen lassen.
  let shownCar = null;
  $effect.pre(() => {
    const id = sel.carId;
    if (id === shownCar) return;
    shownCar = id;
    overview = null;
    dlg = null;
    stale = false;
    typeFilter = null;
    error = '';
    const saved = store.get(UNIT_KEY + id);
    picked = saved === 'mi' || saved === 'km' ? saved : '';
  });

  // Laufende Nummer: Antworten überholter Anfragen werden verworfen.
  let seq = 0;
  async function load(id) {
    const s = ++seq;
    try {
      const data = await api.get(`/api/cars/${id}/maintenance`);
      if (s !== seq) return;
      overview = data;
      error = '';
      stale = false;
    } catch (e) {
      if (s !== seq) return;
      error = e.message;
      stale = false;
    }
  }
  $effect(() => {
    void quick.version;
    if (sel.carId != null) load(sel.carId);
  });

  // Was sonst noch ansteht; fehlt es, bleibt die Wartungsliste trotzdem stehen.
  const of = path => resource(() => (sel.carId == null ? null : `/api/cars/${sel.carId}/${path}`));
  const todos = of('todos');
  const tires = of('tires');

  function setView(v) {
    view = v;
    store.set(VIEW_KEY, v);
  }
  function setUnit(u) {
    picked = u === carUnit ? '' : u;
    store.set(UNIT_KEY + sel.carId, picked);
  }
  // Antwort einer Einstellungsänderung: komplette Übersicht des Fahrzeugs id
  function apply(id, data) {
    if (id !== sel.carId) return;
    seq++;
    overview = data;
    stale = false;
  }
  const reload = () => load(sel.carId);
  function saved() {
    dlg = null;
    stale = true;
    reload();
  }
  function openVisit(visit, preTypeId = null) {
    if (!stale) dlg = { kind: 'visit', visit, preTypeId };
  }
  const newVisit = (preTypeId = null) => openVisit(null, preTypeId);
  function history(typeId) {
    typeFilter = typeId;
    setView('history');
  }
</script>

{#snippet menu()}
  <button type="button" onclick={() => (dlg = { kind: 'types' })}>Arten auswählen</button>
  <button type="button" onclick={() => (dlg = { kind: 'intervals' })}>Intervalle</button>
  <button type="button" onclick={() => setUnit(unit === 'mi' ? 'km' : 'mi')}>Strecken in {unit === 'mi' ? 'Kilometern' : 'Meilen'} zeigen</button>
{/snippet}

<PageHead
  title="Wartung" {sel} menu={car && overview ? menu : null}
  sub={overview ? `Stand ${dist(overview.currentMileageKm ?? 0, unit)} · Kosten gesamt ${eur(overview.totalCents)}` : ''}
>
  {#if car && overview}
    <div class="seg">
      <button type="button" aria-pressed={view === 'cards'} onclick={() => setView('cards')}>Übersicht</button>
      <button type="button" aria-pressed={view === 'history'} onclick={() => setView('history')}>Verlauf</button>
    </div>
    <button class="btn primary" type="button" onclick={() => newVisit()} disabled={stale}>Wartung erfassen</button>
  {/if}
</PageHead>

{#if sel.error || error}<div class="errline">{sel.error || error}</div>{/if}

{#if !sel.loaded}
  <p class="muted">Wird geladen …</p>
{:else if !car}
  <div class="empty">
    Du hast noch kein Fahrzeug. Lege zuerst eines an, dann kannst du Wartungen erfassen.
    <div style="margin-top:12px"><button class="btn primary" type="button" onclick={() => go('/cars/new')}>Fahrzeug hinzufügen</button></div>
  </div>
{:else}
  {#if !overview}
    {#if !error}<p class="muted">Wird geladen …</p>{/if}
  {:else if view === 'cards'}
    {#key car.id}
      <MaintList {car} todos={todos.data ?? []} tires={tires.data?.sets ?? []} entries={overview.types} {unit} onnew={newVisit} onhistory={history} ontypes={() => (dlg = { kind: 'types' })} />
    {/key}
  {:else}
    {#key car.id}
      <MaintHistory
        visits={overview.visits} entries={overview.types} {unit} bind:typeId={typeFilter}
        onedit={visit => openVisit(visit)}
      />
    {/key}
  {/if}

  {#if overview && dlg?.kind === 'visit'}
    <VisitDialog {car} {overview} visit={dlg.visit} preTypeId={dlg.preTypeId} onsaved={saved} onclose={() => (dlg = null)} />
  {:else if overview && dlg?.kind === 'types'}
    <TypesDialog {car} entries={overview.types} onapply={apply} onclose={() => (dlg = null)} />
  {:else if overview && dlg?.kind === 'intervals'}
    <IntervalsDialog {car} entries={overview.types} onapply={apply} onreload={reload} oncar={sel.replace} onclose={() => (dlg = null)} />
  {/if}
{/if}
