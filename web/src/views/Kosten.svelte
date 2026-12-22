<script>
  import { go } from '../lib/router.svelte.js';
  import { store } from '../lib/storage.js';
  import { carSelection } from '../lib/carSelection.svelte.js';
  import { quick } from '../lib/quick.svelte.js';
  import { resource } from '../lib/resource.svelte.js';
  import { eur } from '../lib/format.js';
  import { PERIODS, perDistanceText } from '../lib/dashboard.js';
  import PageHead from '../components/PageHead.svelte';
  import CarSelect from '../components/CarSelect.svelte';
  import CostBreakdown from '../components/CostBreakdown.svelte';
  import YearTable from './kosten/YearTable.svelte';
  import EntryList from './kosten/EntryList.svelte';
  import EntryDialog from './kosten/EntryDialog.svelte';

  const VIEW_KEY = 'pistonary.kosten.view';

  const sel = carSelection('kosten');
  const car = $derived(sel.car);
  const unit = $derived(car?.odoUnit === 'mi' ? 'mi' : 'km');

  let months = $state(0);
  let view = $state(store.get(VIEW_KEY) === 'expense' ? 'expense' : 'event');
  let dlg = $state(null); // null | { kind, item }

  // Jeder Abschnitt lädt für sich: ein Fehler lässt die übrigen stehen.
  const of = path => () => (sel.carId == null ? null : `/api/cars/${sel.carId}/${path()}`);
  const costs = resource(of(() => `costs?months=${months}`));
  const years = resource(of(() => 'costs/years'));
  const events = resource(of(() => 'events'));
  const expenses = resource(of(() => 'expenses'));
  const list = $derived(view === 'event' ? events : expenses);
  const perDistance = $derived(perDistanceText(costs.data?.per100KmCents, unit));

  // Fahrzeugwechsel: offenen Dialog des alten Fahrzeugs schließen.
  $effect.pre(() => {
    void sel.carId;
    dlg = null;
  });

  function setView(v) {
    view = v;
    store.set(VIEW_KEY, v);
  }
  function saved() {
    dlg = null;
    quick.saved(); // lädt alle Abschnitte neu
  }
</script>

<PageHead title="Kosten" sub={car ? `${car.manufacturer} ${car.model}` : ''} />

{#if sel.error}<div class="errline">{sel.error}</div>{/if}

{#if !sel.loaded}
  <p class="muted">Wird geladen …</p>
{:else if !car}
  <div class="empty">
    Du hast noch kein Fahrzeug. Lege zuerst eines an, dann kannst du Kosten erfassen.
    <div style="margin-top:12px"><button class="btn primary" type="button" onclick={() => go('/cars/new')}>Fahrzeug hinzufügen</button></div>
  </div>
{:else}
  <CarSelect cars={sel.cars} value={car.id} onpick={sel.pick} />
  <p class="small muted" style="margin:0">
    Regelmäßige Arbeiten gehören unter <a href="#/wartung/{car.id}">Wartung</a>, Reparaturen, Umbauten und Schäden zu den Ereignissen, alles Übrige (Zubehör, Parken, Maut) zu den sonstigen Kosten.
  </p>

  <section class="card">
    <header>
      <div>
        <div class="label">Gesamtkosten · {PERIODS[months]}</div>
        <h2 class="num">{costs.data ? eur(costs.data.totalCents) : '–'}</h2>
        {#if costs.data}
          <div class="small muted">Ø {eur(costs.data.perMonthCents)} pro Monat{perDistance ? ` · ${perDistance} (Sprit, Wartung und Ereignisse von der ersten bis zur letzten Tankung)` : ''}</div>
        {/if}
      </div>
    </header>
    <CostBreakdown costs={costs.data} error={costs.error} bind:months />
  </section>

  <YearTable years={years.data} error={years.error} {unit} />

  <div class="seg" style="align-self:flex-start">
    <button type="button" aria-pressed={view === 'event'} onclick={() => setView('event')}>Ereignisse</button>
    <button type="button" aria-pressed={view === 'expense'} onclick={() => setView('expense')}>Sonstige Kosten</button>
  </div>
  {#key `${car.id}:${view}`}
    <EntryList
      kind={view} items={list.data} error={list.error} {unit}
      onnew={() => (dlg = { kind: view, item: null })} onedit={item => (dlg = { kind: view, item })}
    />
  {/key}

  {#if dlg}
    <EntryDialog {car} kind={dlg.kind} item={dlg.item} others={expenses.data ?? []} onsaved={saved} onclose={() => (dlg = null)} />
  {/if}
{/if}
