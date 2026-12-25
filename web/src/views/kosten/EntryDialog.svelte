<script>
  // Andere Kosten anlegen und bearbeiten: Ausgabe oder Umbau, Schaden … (siehe costs.js).
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import {
    EVENT_TYPES, costForm, kindOptions, toEventInput, toExpenseInput, validateEvent, validateExpense, categories,
  } from '../../lib/costs.js';
  import { readingHint, toReadings } from '../../lib/refuel.js';
  import { resource } from '../../lib/resource.svelte.js';
  import Dialog from '../../components/Dialog.svelte';
  import OdoField from '../../components/OdoField.svelte';
  import Summary from '../../components/Summary.svelte';
  import { quick } from '../../lib/quick.svelte.js';
  import { summary } from '../../lib/format.js';

  // item = bestehender Eintrag samt kind oder null (neu). others = vorhandene Ausgaben (Kategorie-Vorschläge).
  let { car, item, others = [], onsaved, onclose } = $props();

  const unit = untrack(() => (car.odoUnit === 'mi' ? 'mi' : 'km'));
  const today = new Date().toLocaleDateString('sv-SE');
  let f = $state(untrack(() => ({ ...costForm(item, unit, today), odo: unit })));
  const isEvent = $derived(f.type !== 'expense');
  const types = untrack(() => kindOptions(item));
  let error = $state('');
  let busy = $state(false);
  let details = $state(untrack(() => !!item));
  let open = $state(true);
  const suggestions = $derived(categories(others));

  // Vergleichsstände für den km-Hinweis; fehlt etwas, gibt es nur weniger Hinweise.
  const of = path => resource(() => (isEvent ? `/api/cars/${car.id}/${path}` : null));
  const refuelings = of('refuelings');
  const events = of('events');
  const overview = of('maintenance');
  const hint = $derived(isEvent
    ? readingHint(toEventInput(f, unit, item?.mileageKm ?? null), toReadings(refuelings.data, overview.data?.visits, events.data), {
      self: item && { kind: 'event', id: item.id }, currentKm: overview.data?.currentMileageKm || null, today, odoUnit: unit,
    })
    : '');

  async function run(request) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await request();
      open = false;
      onsaved();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  function save() {
    const input = isEvent ? toEventInput(f, unit, item?.mileageKm ?? null) : toExpenseInput(f);
    error = isEvent ? validateEvent(input) : validateExpense(input);
    if (error) return;
    const path = isEvent ? 'events' : 'expenses';
    run(() => (item ? api.put(`/api/${path}/${item.id}`, input) : api.post(`/api/cars/${car.id}/${path}`, input)));
  }

  // Reparaturen und Arbeiten gehören zur Wartung; gespeichert wird erst im Termin.
  const movable = untrack(() => item?.kind === 'event' && !['modification', 'accident'].includes(item.type));
  function move() {
    const input = toEventInput(f, unit, item.mileageKm);
    error = validateEvent(input);
    if (error) return;
    open = false;
    quick.open({ kind: 'visit', carId: car.id, event: { ...input, id: item.id } });
  }

  function remove() {
    run(() => api.del(`/api/${isEvent ? 'events' : 'expenses'}/${item.id}`));
  }

  const title = untrack(() => (item ? 'Eintrag bearbeiten' : 'Andere Kosten'));
</script>

<Dialog {open} {title} onsubmit={save} {onclose}>
  <p class="small muted" style="margin:0">
    {car.manufacturer} {car.model}. Für Zubehör, Parken, Umbauten oder Schäden. Reparaturen und Teile erfasst du unter Wartung.
  </p>
  <label class="f"><span class="req">Wofür?</span><input type="text" maxlength="200" placeholder="z. B. Fußmatten" bind:value={f.title}></label>
  <label class="f"><span class:req={!isEvent}>Kosten (€)</span><input type="number" min="0" step="0.01" inputmode="decimal" bind:value={f.cost}></label>
  <Summary bind:open={details} text={summary(f.date, today, isEvent ? EVENT_TYPES[f.type] : f.category || 'Ausgabe')} label="Datum und Art ändern">
    <div class="fgrid">
      <label class="f"><span class="req">Datum</span><input type="date" bind:value={f.date}></label>
      {#if types.length > 1}
        <label class="f">
          <span>Art</span>
          <select bind:value={f.type}>{#each types as [k, l] (k)}<option value={k}>{l}</option>{/each}</select>
        </label>
      {/if}
      {#if !isEvent}
        <label class="f">
          <span>Kategorie</span>
          <input type="text" maxlength="100" list="expense-categories" bind:value={f.category}>
          <datalist id="expense-categories">{#each suggestions as c}<option value={c}></option>{/each}</datalist>
        </label>
      {/if}
    </div>
  </Summary>
  {#if movable && isEvent}<button type="button" class="btn" style="align-self:flex-start" onclick={move} disabled={busy}>Zur Wartung verschieben</button>{/if}
  {#if hint}<div class="warnline" role="status">{hint}</div>{/if}
  <details class="sec" open={untrack(() => !!f.notes || (isEvent && (!!f.description || f.mileage !== '')))}>
    <summary>{isEvent ? 'Tachostand, Beschreibung, Notiz' : 'Notiz'}</summary>
    <div class="stack">
      {#if isEvent}
        <OdoField bind:value={f.mileage} bind:odo={f.odo} {unit} oldKm={item?.mileageKm ?? null} />
        <label class="f"><span>Beschreibung</span><textarea maxlength="2000" bind:value={f.description}></textarea></label>
      {/if}
      <label class="f"><span>Notiz</span><textarea maxlength="2000" bind:value={f.notes}></textarea></label>
    </div>
  </details>
  <div class="errline" role="alert">{error}</div>
  {#snippet actions()}
    {#if item}<button type="button" class="btn danger left" onclick={remove} disabled={busy}>Löschen</button>{/if}
    <button type="button" class="btn" onclick={() => (open = false)}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
  {/snippet}
</Dialog>
