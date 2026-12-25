<script>
  import { untrack } from 'svelte';
  import { api } from '../lib/api.js';
  import { newKey } from '../lib/attachments.js';
  import { offline } from '../lib/offline.svelte.js';
  import { createOrQueue } from '../lib/offline.js';
  import { session } from '../lib/session.svelte.js';
  import { num, MI, parseDecimal, summary } from '../lib/format.js';
  import { emptyRefuelForm, refuelToForm, recalc, toRefuelInput, validateRefuel, refuelHint } from '../lib/refuel.js';
  import Dialog from '../components/Dialog.svelte';
  import OdoField from '../components/OdoField.svelte';
  import Summary from '../components/Summary.svelte';

  // refuel = bestehende Tankung (Bearbeiten) oder null (neu). refuelings = alle Tankungen des Fahrzeugs.
  // pending = eine noch nicht übertragene Tankung aus der Warteschlange.
  let { car, refuel, refuelings, pending = null, onsaved, onclose } = $props();

  const today = new Date().toLocaleDateString('sv-SE');
  // Der Dialog wird je Tankung neu aufgebaut; Startwerte bewusst nur einmal lesen.
  const last = untrack(() => (refuelings.length ? refuelings[refuelings.length - 1] : null));
  const unit = untrack(() => car.odoUnit);
  const existing = untrack(() => refuel ?? pending?.input ?? null);
  let f = $state({ ...(existing ? refuelToForm(existing, unit) : emptyRefuelForm(today, last)), odo: unit });
  // Bleibt für jeden weiteren Versuch dieses Dialogs gleich.
  const key = untrack(() => pending?.key ?? newKey());
  // Schon beim Öffnen: nach einem 401 ist niemand mehr angemeldet.
  const userId = untrack(() => session.user?.id);
  // Ohne Vorgängerin gibt es nichts zu übernehmen: dann gleich die Felder zeigen.
  let details = $state(!!existing || !last);
  let order = ['ppl', 'l', 'p']; // zuletzt bearbeitet = hinten
  let error = $state('');
  let busy = $state(false);
  let open = $state(true);

  const grades = $derived([...new Set(refuelings.map(r => r.grade).filter(Boolean))]);
  const stations = $derived([...new Set(refuelings.map(r => r.station).filter(Boolean))]);

  const hint = $derived(refuelHint(toRefuelInput(f, unit, existing?.mileageKm ?? null), refuelings, refuel?.id ?? null, unit));

  function calc(which) {
    order = recalc(f, order, which);
  }

  async function save() {
    error = '';
    const input = toRefuelInput(f, unit, existing?.mileageKm ?? null);
    const problem = validateRefuel(input);
    if (problem) {
      error = problem;
      return;
    }
    busy = true;
    try {
      if (pending) await offline.update(pending, input);
      else if (refuel) await api.put(`/api/refuelings/${refuel.id}`, input);
      else await create(input);
      open = false;
      onsaved();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  async function create(input) {
    const entry = { key, userId, carId: car.id, carCreatedAt: car.createdAt,
      car: `${car.manufacturer} ${car.model}`, odoUnit: unit, input };
    const result = await createOrQueue(
      () => api.post(`/api/cars/${entry.carId}/refuelings`, { ...input, key }),
      () => offline.add(entry),
    );
    if (result === 'queued' && !session.user) {
      session.notice = 'Die Tankung ist auf diesem Gerät gespeichert und wird nach der Anmeldung gesendet.';
    }
  }

  async function remove() {
    busy = true;
    try {
      await api.del(`/api/refuelings/${refuel.id}`);
      open = false;
      onsaved();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={pending ? 'Wartende Tankung' : refuel ? 'Tankung bearbeiten' : 'Neue Tankung'} onsubmit={save} {onclose}>
  <p class="small muted" style="margin:0">
    {car.manufacturer} {car.model}{#if !refuel && last}{' · zuletzt '}{num(unit === 'mi' ? last.mileageKm / MI : last.mileageKm, 0)} {unit === 'mi' ? 'mi' : 'km'} am {last.date.slice(8)}.{last.date.slice(5, 7)}.{last.date.slice(0, 4)}{/if}
  </p>
  <OdoField bind:value={f.mileage} bind:odo={f.odo} {unit} oldKm={existing?.mileageKm ?? null} required />
  {#if hint}<div class="warnline" role="status">{hint}</div>{/if}
  <div class="pair">
    <label class="f"><span class="req">Liter</span><input type="number" min="0" step="0.01" inputmode="decimal" bind:value={f.liters} oninput={() => calc('l')}></label>
    <label class="f"><span class="req">Gesamtpreis (€)</span><input type="number" min="0" step="0.01" inputmode="decimal" bind:value={f.total} oninput={() => calc('p')}></label>
  </div>
  {#if parseDecimal(f.ppl) != null}<p class="small muted num" style="margin:-6px 0 0">{num(parseDecimal(f.ppl), 3)} € pro Liter</p>{/if}
  <label class="check"><input type="checkbox" bind:checked={f.partial}>Nicht vollgetankt</label>
  <Summary bind:open={details} text={summary(f.date, today, f.grade, f.station)} label="Datum, Sorte und Tankstelle ändern">
    <label class="f"><span class="req">Datum</span><input type="date" bind:value={f.date}></label>
    <div class="fgrid">
      <label class="f">
        <span>Sorte</span>
        <input type="text" list="grades" bind:value={f.grade} placeholder="z. B. Super E10">
        <datalist id="grades">{#each grades as g}<option value={g}></option>{/each}</datalist>
      </label>
      <label class="f">
        <span>Tankstelle</span>
        <input type="text" list="stations" bind:value={f.station}>
        <datalist id="stations">{#each stations as s}<option value={s}></option>{/each}</datalist>
      </label>
    </div>
  </Summary>
  <details class="sec" open={untrack(() => f.missed || !!f.notes)}>
    <summary>Weitere Angaben</summary>
    <div class="stack">
      <label class="f"><span>€ pro Liter</span><input type="number" min="0" step="0.001" inputmode="decimal" bind:value={f.ppl} oninput={() => calc('ppl')}></label>
      <p class="small muted" style="margin:-6px 0 0">Von Liter, Gesamtpreis und Literpreis reichen zwei, der dritte wird berechnet.</p>
      <label class="check"><input type="checkbox" bind:checked={f.missed}>Vorherige Tankung fehlt</label>
      <p class="small muted" style="margin:-8px 0 0 26px">Dann wird für diesen Abschnitt kein Verbrauch berechnet, statt einen falschen Wert zu zeigen.</p>
      <label class="f"><span>Notiz</span><textarea bind:value={f.notes}></textarea></label>
    </div>
  </details>
  <div class="errline">{error}</div>
  {#snippet actions()}
    {#if refuel}<button type="button" class="btn danger left" onclick={remove} disabled={busy}>Löschen</button>{/if}
    <button type="button" class="btn" onclick={() => (open = false)}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
  {/snippet}
</Dialog>
