<script>
  import { go } from '../lib/router.svelte.js';
  import { carSelection } from '../lib/carSelection.svelte.js';
  import { quick } from '../lib/quick.svelte.js';
  import { resource } from '../lib/resource.svelte.js';
  import { eur } from '../lib/format.js';
  import { mergeEntries } from '../lib/costs.js';
  import { PERIODS, perDistanceText } from '../lib/dashboard.js';
  import PageHead from '../components/PageHead.svelte';
  import CostBreakdown from '../components/CostBreakdown.svelte';
  import YearTable from './kosten/YearTable.svelte';
  import EntryList from './kosten/EntryList.svelte';
  import EntryDialog from './kosten/EntryDialog.svelte';

  const sel = carSelection('kosten');
  const car = $derived(sel.car);
  const unit = $derived(car?.odoUnit === 'mi' ? 'mi' : 'km');

  let months = $state(0);
  let dlg = $state(null); // null | { item }

  // Jeder Abschnitt lädt für sich: ein Fehler lässt die übrigen stehen.
  const of = path => () => (sel.carId == null ? null : `/api/cars/${sel.carId}/${path()}`);
  const costs = resource(of(() => `costs?months=${months}`));
  const years = resource(of(() => 'costs/years'));
  const events = resource(of(() => 'events'));
  const expenses = resource(of(() => 'expenses'));
  const list = $derived(events.data && expenses.data ? mergeEntries(events.data, expenses.data) : null);
  const perDistance = $derived(perDistanceText(costs.data?.per100KmCents, unit));

  // Fahrzeugwechsel: offenen Dialog des alten Fahrzeugs schließen.
  $effect.pre(() => {
    void sel.carId;
    dlg = null;
  });

  function saved() {
    dlg = null;
    quick.saved(); // lädt alle Abschnitte neu
  }
</script>

<PageHead title="Kosten" {sel} />

{#if sel.error}<div class="errline">{sel.error}</div>{/if}

{#if !sel.loaded}
  <p class="muted">Wird geladen …</p>
{:else if !car}
  <div class="empty">
    Du hast noch kein Fahrzeug. Lege zuerst eines an, dann kannst du Kosten erfassen.
    <div style="margin-top:12px"><button class="btn primary" type="button" onclick={() => go('/cars/new')}>Fahrzeug hinzufügen</button></div>
  </div>
{:else}
  <section class="card">
    <header>
      <div>
        <div class="label">Gesamtkosten · {PERIODS[months]}</div>
        <h2 class="num">{costs.data ? eur(costs.data.totalCents) : '–'}</h2>
        {#if costs.data}
          <div class="small muted">Ø {eur(costs.data.perMonthCents)} pro Monat{perDistance ? ` · ${perDistance}` : ''}</div>
        {/if}
      </div>
    </header>
    <CostBreakdown costs={costs.data} error={costs.error} bind:months />
  </section>

  <YearTable years={years.data} error={years.error} {unit} />

  {#key car.id}
    <EntryList
      items={list} error={events.error || expenses.error} {unit}
      onnew={() => (dlg = { item: null })} onedit={item => (dlg = { item })}
    />
  {/key}

  {#if dlg}
    <EntryDialog {car} item={dlg.item} others={expenses.data ?? []} onsaved={saved} onclose={() => (dlg = null)} />
  {/if}
{/if}
