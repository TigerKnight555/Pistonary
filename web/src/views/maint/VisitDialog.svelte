<script>
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { num, eur, fdate, parseDecimal, odoToKm } from '../../lib/format.js';
  import { visitForm, toVisitInput, validateVisit, totalCents, emptyPosition, emptyPart, partToForm, lastParts, visitHints, OILS } from '../../lib/maint.js';
  import { readingHint, toReadings } from '../../lib/refuel.js';
  import { resource } from '../../lib/resource.svelte.js';
  import Dialog from '../../components/Dialog.svelte';
  import VisitPosition from './VisitPosition.svelte';
  import Thumbs from '../../components/Thumbs.svelte';
  import { shrinkImage } from '../../lib/image.js';
  import { suggestedTireSet, replacedSet } from '../../lib/garage.js';
  import TireDialog from '../car/TireDialog.svelte';
  import { usedParts, numberFor, mainNumber } from '../../lib/parts.js';
  import { MAX_VISIT_IMAGES, RECEIPT_SIZE, KIND_LABELS, attachmentUrl, roomFor, saveVisitWithImages } from '../../lib/attachments.js';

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
  const catalog = resource(() => `/api/cars/${car.id}/catalog`);
  const used = $derived(usedParts(overview.visits));
  const partNames = $derived([...new Set([...(catalog.data ?? []).map(e => e.name), ...used.map(u => u.name)])]);
  const fromCatalog = $derived(
    (catalog.data ?? []).filter(e => e.typeId != null && f.positions.some(p => p.on && p.typeId === e.typeId)),
  );
  const more = $derived(overview.types.map(e => e.type).filter(t => t.key === 'other' || !f.positions.some(p => p.typeId === t.id)));
  const tires = resource(() => `/api/cars/${car.id}/tires`);
  const sets = $derived(tires.data?.sets ?? []);
  // Vorgeschlagen wird nur bei neuen Terminen.
  const suggestedId = $derived(untrack(() => visit) ? null : suggestedTireSet(tires.data, f.date));
  // Nach neuen Reifen: Satzdaten nachtragen (überspringbar), erst dann ist der Termin fertig.
  let followUp = $state(null);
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

  function fillNumber(part) {
    if (!part.partNo.trim()) part.partNo = numberFor(part.name, catalog.data ?? [], used);
  }
  function takeCatalogPart(e) {
    f.parts.push({ ...emptyPart(), name: e.name, partNo: mainNumber(e) });
  }

  /* Belege und Fotos: hochgeladen wird erst nach dem Speichern des Termins. */
  // Was schon erledigt ist, merkt sich der Zustand für einen neuen Versuch.
  const job = { savedId: untrack(() => visit?.id ?? null), removed: [], pending: [] };
  let images = $state(untrack(() => (visit?.attachments ?? []).map(a => ({ key: a.id, url: attachmentUrl(a), label: KIND_LABELS[a.kind], id: a.id }))));
  let progress = $state('');
  let reading = $state(0);
  let uid = 0;
  let written = false; // Termin gespeichert, aber der Aufrufer weiß es noch nicht

  async function addImages(event, kind) {
    const files = [...event.currentTarget.files];
    event.currentTarget.value = '';
    const n = roomFor(images.length + reading, files.length, MAX_VISIT_IMAGES);
    error = n < files.length ? `Je Termin sind höchstens ${MAX_VISIT_IMAGES} Bilder möglich.` : '';
    reading += n;
    for (const file of files.slice(0, n)) {
      try {
        const blob = await shrinkImage(file, RECEIPT_SIZE, RECEIPT_SIZE);
        if (destroyed) return; // sonst bliebe die Objekt-URL für immer
        const p = { key: `neu${++uid}`, kind, blob, url: URL.createObjectURL(blob), label: KIND_LABELS[kind] };
        job.pending.push(p);
        images.push(p);
      } catch (e) {
        error = e.message;
      } finally {
        reading--;
      }
    }
  }

  function removeImage(key) {
    const i = images.findIndex(a => a.key === key);
    const [a] = images.splice(i, 1);
    if (a.blob) {
      job.pending.splice(job.pending.findIndex(p => p.key === key), 1);
      URL.revokeObjectURL(a.url);
    } else {
      job.removed.push(a.id);
    }
  }

  // Ein hochgeladenes Bild ist ab jetzt ein gespeichertes.
  function uploaded(p, saved) {
    const i = images.findIndex(a => a.key === p.key);
    if (i >= 0) images[i] = { key: saved.id, id: saved.id, url: attachmentUrl(saved), label: p.label };
    URL.revokeObjectURL(p.url);
  }

  let destroyed = false;
  onDestroy(() => {
    destroyed = true;
    job.pending.forEach(p => URL.revokeObjectURL(p.url));
  });

  // Schließen nach einem gescheiterten Bild: der Termin ist trotzdem gespeichert.
  function closed() {
    if (followUp) return;
    if (written) {
      written = false;
      onsaved();
    } else onclose();
  }

  async function run(request, next = () => null) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await request();
      written = false;
      followUp = next();
      open = false;
      if (!followUp) onsaved();
    } catch (e) {
      written = job.savedId != null;
      error = e.message;
    } finally {
      busy = false;
    }
  }

  function save() {
    const input = toVisitInput(f, unit, suggestedId);
    error = validateVisit(input);
    if (error || reading) return;
    const keys = Object.fromEntries(f.positions.map(p => [p.typeId, p.typeKey]));
    run(
      () => saveVisitWithImages(api, job, {
        carId: car.id, input, todoId: todo?.id ?? null, onprogress: t => (progress = t), onuploaded: uploaded,
      }),
      () => replacedSet(input, keys, visit, sets),
    );
  }

  function remove() {
    if (confirm('Diesen Termin mit allen Positionen, Teilen und Bildern wirklich löschen?')) run(() => api.del(`/api/visits/${visit.id}`));
  }
</script>

<Dialog {open} title={visit ? 'Wartung bearbeiten' : 'Wartung erfassen'} onsubmit={save} onclose={closed} locked={busy}>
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
          <input type="text" list="partnames" aria-label="Teil oder Material" placeholder="Teil / Material" bind:value={part.name} onchange={() => fillNumber(part)}>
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
    {#each fromCatalog as e (e.id)}
      <div class="row small" style="margin-top:6px">
        <span>Aus deinem Katalog: <strong>{e.name}</strong> {e.oemNo}
          {#if e.numbers.length}<span class="muted">(alternativ {e.numbers.map(n => `${n.brand} ${n.number}`.trim()).join(', ')})</span>{/if}</span>
        <button type="button" class="btn small" onclick={() => takeCatalogPart(e)}>Als Teil eintragen</button>
      </div>
    {/each}
  </div>

  <div>
    <div class="label" style="margin-bottom:6px">Belege &amp; Fotos</div>
    <Thumbs items={images} onremove={removeImage} disabled={busy} />
    <div class="row" style="margin-top:8px">
      {#each [['invoice', '+ Beleg'], ['photo', '+ Foto']] as [kind, label] (kind)}
        <label class="btn filebtn" class:disabled={busy || images.length >= MAX_VISIT_IMAGES}>
          {label}
          <input type="file" accept="image/*" multiple disabled={busy || images.length >= MAX_VISIT_IMAGES} onchange={e => addImages(e, kind)}>
        </label>
      {/each}
    </div>
    <p class="small muted" style="margin:6px 0 0">Rechnung, Kassenbon, Foto vom Teil: bis zu {MAX_VISIT_IMAGES} Bilder, sie werden verkleinert gespeichert.</p>
    {#if reading}<p class="small muted" role="status" style="margin:0">Bild wird gelesen …</p>{/if}
    {#if progress}<p class="small muted" role="status" style="margin:0">{progress}</p>{/if}
  </div>

  <div class="row" style="justify-content:space-between"><span class="label">Gesamtkosten</span><strong class="num">{eur(total)}</strong></div>
  <label class="f"><span>Notizen</span><textarea bind:value={f.notes}></textarea></label>
  <div class="errline" role="alert">{error}</div>
  {#snippet actions()}
    {#if visit}<button type="button" class="btn danger left" onclick={remove} disabled={busy}>Löschen</button>{/if}
    <button type="button" class="btn" onclick={() => (open = false)} disabled={busy}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy || reading > 0}>Speichern</button>
  {/snippet}
</Dialog>

{#if followUp}
  <TireDialog {car} item={followUp} followUp onclose={onsaved} />
{/if}

<style>
  .part { display: grid; grid-template-columns: 2fr 1fr 90px auto; gap: 6px; align-items: center; }
  .part input { min-width: 0; }
</style>
