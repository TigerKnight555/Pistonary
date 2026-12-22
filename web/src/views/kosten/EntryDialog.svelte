<script>
  // Ereignis (kind 'event') oder sonstige Kosten ('expense') anlegen und bearbeiten.
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import {
    EVENT_TYPES, eventForm, toEventInput, expenseForm, toExpenseInput, validateEvent, validateExpense, categories,
  } from '../../lib/costs.js';
  import { readingHint, toReadings } from '../../lib/refuel.js';
  import { resource } from '../../lib/resource.svelte.js';
  import Dialog from '../../components/Dialog.svelte';

  // item = bestehender Eintrag oder null (neu). others = vorhandene Ausgaben (Kategorie-Vorschläge).
  let { kind, car, item, others = [], onsaved, onclose } = $props();

  const isEvent = untrack(() => kind === 'event');
  const unit = untrack(() => (car.odoUnit === 'mi' ? 'mi' : 'km'));
  const today = new Date().toLocaleDateString('sv-SE');
  let f = $state(untrack(() => (isEvent ? eventForm(item, unit, today) : expenseForm(item, today))));
  let error = $state('');
  let busy = $state(false);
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

  function remove() {
    const question = isEvent ? 'Dieses Ereignis wirklich löschen?' : 'Diese Ausgabe wirklich löschen?';
    if (confirm(question)) run(() => api.del(`/api/${isEvent ? 'events' : 'expenses'}/${item.id}`));
  }

  const title = $derived(isEvent ? (item ? 'Ereignis bearbeiten' : 'Neues Ereignis') : item ? 'Ausgabe bearbeiten' : 'Sonstige Kosten');
</script>

<Dialog {open} {title} onsubmit={save} {onclose}>
  <p class="small muted" style="margin:0">
    {car.manufacturer} {car.model}. {isEvent
      ? 'Für Reparaturen, Umbauten, Unfälle und Ähnliches. Regelmäßige Arbeiten gehören unter Wartung.'
      : 'Für alles ohne Werkstattbezug, z. B. Zubehör, Parken oder Maut.'}
  </p>
  {#if isEvent}
    <label class="f"><span class="req">Titel</span><input type="text" maxlength="200" placeholder="z. B. Auspuff geschweißt" bind:value={f.title}></label>
    <div class="fgrid">
      <label class="f">
        <span class="req">Typ</span>
        <select bind:value={f.type}>
          {#each Object.entries(EVENT_TYPES) as [k, l] (k)}<option value={k}>{l}</option>{/each}
        </select>
      </label>
      <label class="f"><span class="req">Datum</span><input type="date" bind:value={f.date}></label>
      <label class="f">
        <span>Tachostand ({unit === 'mi' ? 'Meilen' : 'km'})</span>
        <input type="number" min="0" step="any" inputmode="decimal" bind:value={f.mileage}>
      </label>
      <label class="f"><span>Kosten (€)</span><input type="number" min="0" step="0.01" inputmode="decimal" bind:value={f.cost}></label>
    </div>
    {#if hint}<div class="warnline" role="status">{hint}</div>{/if}
    <label class="f"><span>Beschreibung</span><textarea maxlength="2000" bind:value={f.description}></textarea></label>
  {:else}
    <div class="fgrid">
      <label class="f"><span class="req">Datum</span><input type="date" bind:value={f.date}></label>
      <label class="f"><span class="req">Betrag (€)</span><input type="number" min="0" step="0.01" inputmode="decimal" bind:value={f.amount}></label>
    </div>
    <label class="f"><span class="req">Beschreibung</span><input type="text" maxlength="200" placeholder="z. B. Fußmatten" bind:value={f.description}></label>
    <label class="f">
      <span>Kategorie</span>
      <input type="text" maxlength="100" list="expense-categories" bind:value={f.category}>
      <datalist id="expense-categories">{#each suggestions as c}<option value={c}></option>{/each}</datalist>
    </label>
  {/if}
  <label class="f"><span>Notiz</span><textarea maxlength="2000" bind:value={f.notes}></textarea></label>
  <div class="errline" role="alert">{error}</div>
  {#snippet actions()}
    {#if item}<button type="button" class="btn danger left" onclick={remove} disabled={busy}>Löschen</button>{/if}
    <button type="button" class="btn" onclick={() => (open = false)}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
  {/snippet}
</Dialog>
