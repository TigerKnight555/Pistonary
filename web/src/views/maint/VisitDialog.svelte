<script>
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { num, eur, fdate, parseDecimal, odoToKm } from '../../lib/format.js';
  import { visitForm, toVisitInput, validateVisit, totalCents, emptyPosition, emptyPart, partToForm, lastParts, visitHints, OILS } from '../../lib/maint.js';
  import { readingHint, toReadings } from '../../lib/refuel.js';
  import { resource } from '../../lib/resource.svelte.js';
  import Dialog from '../../components/Dialog.svelte';
  import VisitPosition from './VisitPosition.svelte';

  // todo: Vormerkung, die mit dem neuen Termin erledigt wird.
  let { car, overview, visit, preTypeId, todo = null, onsaved, onclose } = $props();

  // Der Dialog wird je Termin neu aufgebaut; Startwerte bewusst nur einmal lesen.
  const unit = untrack(() => car.odoUnit);
  const today = new Date().toLocaleDateString('sv-SE');
  let addId = $state('');
  let f = $state(untrack(() => visitForm({
    visit, preTypeId, unit, entries: overview.types, currentKm: overview.currentMileageKm,
    lastVisit: overview.visits[0], today, todo,
  })));
  let error = $state('');
  let partsNote = $state('');
  let busy = $state(false);
  let open = $state(true);

  const shops = $derived([...new Set(overview.visits.map(v => v.shop).filter(Boolean))]);
  const partNames = $derived([...new Set(overview.visits.flatMap(v => v.parts.map(p => p.name)).filter(Boolean))]);
  const more = $derived(overview.types.map(e => e.type).filter(t => t.key === 'other' || !f.positions.some(p => p.typeId === t.id)));
  const tires = resource(() => `/api/cars/${car.id}/tires`);
  const sets = $derived(tires.data?.sets ?? []);
  // Vorgeschlagen wird nur bei neuen Terminen.
  const suggestedId = $derived(untrack(() => visit) ? null : (tires.data?.suggestedId ?? null));
  const hints = $derived(visitHints(toVisitInput(f, unit), today));
  // Vergleichsstände für den km-Hinweis; die Termine stecken schon in overview.
  const refuelings = resource(() => `/api/cars/${car.id}/refuelings`);
  const events = resource(() => `/api/cars/${car.id}/events`);
  const hint = $derived(readingHint(toVisitInput(f, unit), toReadings(refuelings.data, overview.visits, events.data), {
    self: visit && { kind: 'visit', id: visit.id }, currentKm: overview.currentMileageKm || null, today, odoUnit: unit,
  }));
  const total = $derived(totalCents(toVisitInput(f, unit)));
  const kmHint = $derived.by(() => {
    const v = parseDecimal(f.mileage);
    return unit === 'mi' && v != null ? `= ${num(odoToKm(v, unit, f.oldMileageKm), 1)} km` : '';
  });

  function addType() {
    const t = more.find(x => x.id === Number(addId));
    addId = '';
    if (t) f.positions.push({ ...emptyPosition(t), open: true });
  }

  function takeLastParts() {
    const ids = f.positions.filter(p => p.on).map(p => p.typeId);
    if (!ids.length) {
      partsNote = 'Erst ankreuzen, was gemacht wurde.';
      return;
    }
    const prev = lastParts(overview.visits, ids, visit?.id ?? null, f.parts);
    if (!prev) {
      partsNote = 'Kein früherer Eintrag mit Teilen für diese Arbeiten.';
      return;
    }
    if (!prev.parts.length) {
      partsNote = `Alle Teile vom ${fdate(prev.date)} sind bereits aufgeführt.`;
      return;
    }
    f.parts.push(...prev.parts.map(partToForm));
    partsNote = `Teile vom ${fdate(prev.date)} übernommen, Preise bitte prüfen.`;
  }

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
    const input = toVisitInput(f, unit, suggestedId);
    error = validateVisit(input);
    if (error) return;
    run(() => (visit ? api.put(`/api/visits/${visit.id}`, input) : api.post(`/api/cars/${car.id}/visits`, todo ? { ...input, todoId: todo.id } : input)));
  }

  function remove() {
    if (confirm('Diesen Termin mit allen Positionen und Teilen wirklich löschen?')) run(() => api.del(`/api/visits/${visit.id}`));
  }
</script>

<Dialog {open} title={visit ? 'Wartung bearbeiten' : 'Wartung erfassen'} onsubmit={save} {onclose}>
  <p class="small muted" style="margin:0">{car.manufacturer} {car.model}</p>
  {#if todo}<p class="small" style="margin:0">Erledigt die Vormerkung „{todo.title}“.</p>{/if}
  <div class="fgrid">
    <label class="f"><span class="req">Datum</span><input type="date" bind:value={f.date}></label>
    <label class="f">
      <span>Tachostand ({unit === 'mi' ? 'Meilen' : 'km'})</span>
      <input type="number" min="0" step="any" inputmode="decimal" bind:value={f.mileage}>
      {#if kmHint}<span class="small muted">{kmHint}</span>{/if}
    </label>
  </div>
  {#if hint}<div class="warnline" role="status">{hint}</div>{/if}
  <div class="seg" role="group" aria-label="Durchgeführt von" style="align-self:flex-start">
    <button type="button" aria-pressed={f.performedBy === 'self'} onclick={() => (f.performedBy = 'self')}>Selbst gemacht</button>
    <button type="button" aria-pressed={f.performedBy === 'shop'} onclick={() => (f.performedBy = 'shop')}>Werkstatt</button>
  </div>
  {#if f.performedBy === 'shop'}
    <div class="fgrid">
      <label class="f">
        <span>Werkstatt</span>
        <input type="text" list="shops" bind:value={f.shop}>
        <datalist id="shops">{#each shops as s}<option value={s}></option>{/each}</datalist>
      </label>
      <label class="f"><span>Arbeitslohn (€)</span><input type="number" min="0" step="0.01" inputmode="decimal" bind:value={f.labor}></label>
    </div>
  {/if}
  <label class="f"><span>Beleg-/Rechnungsnr.</span><input type="text" bind:value={f.invoice}></label>
  {#each hints as hint}<p class="small muted" role="status" style="margin:0">{hint}</p>{/each}

  <div>
    <div class="label" style="margin-bottom:6px">Was wurde gemacht?</div>
    {#each f.positions as p, i (p.uid)}
      <VisitPosition bind:pos={f.positions[i]} {unit} {sets} {suggestedId} />
    {/each}
    <datalist id="oils">{#each OILS as o}<option value={o}></option>{/each}</datalist>
    <div class="row" style="margin-top:6px;align-items:flex-end">
      <label class="f" style="flex:1">
        <span>Weitere Art hinzufügen</span>
        <select bind:value={addId}>
          <option value="">Auswählen …</option>
          {#each more as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
        </select>
      </label>
      <button type="button" class="btn" onclick={addType} disabled={!addId}>Hinzufügen</button>
    </div>
  </div>

  <div>
    <div class="label" style="margin-bottom:6px">Teile &amp; Material</div>
    <datalist id="partnames">{#each partNames as n}<option value={n}></option>{/each}</datalist>
    <div style="display:flex;flex-direction:column;gap:6px">
      {#each f.parts as part, i (part.uid)}
        <div class="part">
          <input type="text" list="partnames" aria-label="Teil oder Material" placeholder="Teil / Material" bind:value={part.name}>
          <input type="text" aria-label="Teilenummer" placeholder="Teilenr." bind:value={part.partNo}>
          <input type="number" min="0" step="0.01" aria-label="Preis" placeholder="€" bind:value={part.price}>
          <button type="button" class="icon-btn" aria-label="Teil entfernen" onclick={() => f.parts.splice(i, 1)}>✕</button>
        </div>
      {/each}
    </div>
    <div class="row" style="margin-top:6px">
      <button type="button" class="btn" onclick={() => f.parts.push(emptyPart())}>+ Teil hinzufügen</button>
      <button type="button" class="btn" onclick={takeLastParts}>Teile vom letzten Mal übernehmen</button>
    </div>
    {#if partsNote}<p class="small muted" role="status" style="margin:6px 0 0">{partsNote}</p>{/if}
  </div>

  <div class="row" style="justify-content:space-between"><span class="label">Gesamtkosten</span><strong class="num">{eur(total)}</strong></div>
  <label class="f"><span>Notizen</span><textarea bind:value={f.notes}></textarea></label>
  <div class="errline" role="alert">{error}</div>
  {#snippet actions()}
    {#if visit}<button type="button" class="btn danger left" onclick={remove} disabled={busy}>Löschen</button>{/if}
    <button type="button" class="btn" onclick={() => (open = false)}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
  {/snippet}
</Dialog>

<style>
  .part { display: grid; grid-template-columns: 2fr 1fr 90px auto; gap: 6px; align-items: center; }
  .part input { min-width: 0; }
</style>
