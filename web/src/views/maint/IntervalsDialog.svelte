<script>
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { fdate } from '../../lib/format.js';
  import { toForm, toInput } from '../../lib/carform.js';
  import { UNREC, toTypeInput } from '../../lib/maint.js';
  import Dialog from '../../components/Dialog.svelte';
  import IntervalRow from './IntervalRow.svelte';
  import { isMember } from '../../lib/share.js';

  let { car, entries, onapply, onreload, oncar, onclose } = $props();

  let unrec = $state(untrack(() => car.unrecordedDefault || 'none'));

  let fresh = $state({ label: '', km: '', months: '' });
  let error = $state('');
  let typeError = $state('');
  let busy = $state(false);
  let open = $state(true);

  const unit = $derived(car.odoUnit);

  async function saveDefault() {
    const value = unrec;
    busy = true;
    error = '';
    const id = car.id;
    try {
      // Frisch laden, damit keine veralteten Fahrzeugdaten zurückgeschrieben werden.
      const current = await api.get(`/api/cars/${id}`);
      const updated = await api.put(`/api/cars/${id}`, toInput({ ...toForm(current), unrecordedDefault: value }, current));
      oncar(updated ?? { ...current, unrecordedDefault: value });
      await onreload();
    } catch (err) {
      error = err.message;
    } finally {
      busy = false;
    }
  }

  async function createType() {
    if (busy) return;
    const input = toTypeInput(fresh, unit);
    typeError = input.label ? '' : 'Bitte eine Bezeichnung angeben.';
    if (typeError) return;
    busy = true;
    try {
      const id = car.id;
      const type = await api.post('/api/maintenance/types', input);
      fresh = { label: '', km: '', months: '' };
      // Direkt für dieses Fahrzeug überwachen; die Antwort enthält die neue Übersicht.
      onapply(id, await api.put(`/api/cars/${id}/maintenance/settings/${type.id}`, {
        tracked: true, intervalCustom: false, intervalKm: null, intervalMonths: null, active: true, unrecorded: null,
      }));
    } catch (e) {
      typeError = e.message;
      await onreload();
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title="Intervalle" {onclose}>
  <p class="small muted" style="margin:0">{car.manufacturer} {car.model}. Gelten für Fälligkeit und Status dieses Fahrzeugs.</p>
  <label class="f">
    <span>Wartungen ohne Eintrag</span>
    <select bind:value={unrec} disabled={busy || isMember(car)}>
      {#each Object.entries(UNREC) as [k, l]}<option value={k}>{l}</option>{/each}
    </select>
  </label>
  {#if isMember(car)}
    <p class="small muted" style="margin:-6px 0 0">Diese Vorgabe kann nur {car.ownerName} ändern.</p>
  {:else}
    <button type="button" class="btn" style="align-self:flex-start" onclick={saveDefault} disabled={busy || unrec === (car.unrecordedDefault || 'none')}>Vorgabe speichern</button>
  {/if}
  <p class="small muted" style="margin:-6px 0 0">
    Was gilt für Wartungen, zu denen noch nichts eingetragen ist, z. B. weil sie vor dem Kauf gemacht wurden?
    Kaufdatum: {car.purchaseDate ? fdate(car.purchaseDate) : 'nicht eingetragen (es zählt der erste Eintrag)'}.
  </p>
  <div class="errline" role="alert">{error}</div>

  <div>
    {#each entries.filter(e => e.type.key !== 'other' && (e.tracked || e.type.own || e.interval.custom)) as e (`${car.id}-${e.type.id}`)}
      <IntervalRow {car} entry={e} {onapply} {onreload} />
    {/each}
  </div>

  <fieldset style="border:0;padding:0;margin:0;display:flex;flex-direction:column;gap:8px">
    <legend class="label" style="margin-bottom:6px">Eigene Wartungsart anlegen (für alle Fahrzeuge)</legend>
    <div class="three">
      <label class="f"><span>Bezeichnung</span><input type="text" placeholder="z. B. Klimaservice" bind:value={fresh.label}></label>
      <label class="f"><span>Monate</span><input type="number" min="1" bind:value={fresh.months}></label>
      <label class="f"><span>{unit === 'mi' ? 'Meilen' : 'km'}</span><input type="number" min="1" bind:value={fresh.km}></label>
    </div>
    <div class="errline" role="alert">{typeError}</div>
    <button type="button" class="btn" style="align-self:flex-start" onclick={createType} disabled={busy}>+ Wartungsart anlegen</button>
  </fieldset>
  {#snippet actions()}
    <button type="button" class="btn" onclick={() => (open = false)}>Schließen</button>
  {/snippet}
</Dialog>
