<script>
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { UNREC, intervalText, settingForm, toSettingInput, toTypeInput, intervalKmToForm, mergeForm } from '../../lib/maint.js';

  let { car, entry, onapply, onreload } = $props();

  const unit = untrack(() => car.odoUnit);
  const ownType = e => ({
    label: e.type.label,
    km: intervalKmToForm(e.defaultInterval.km, unit),
    months: e.defaultInterval.months ?? '',
  });
  // Art ändern und löschen kann nur, wer sie angelegt hat.
  const custom = $derived(entry.type.own);
  let f = $state(untrack(() => settingForm(entry, unit)));
  let t = $state(untrack(() => ownType(entry)));
  let error = $state('');
  let note = $state('');
  let busy = $state(false);

  async function run(request) {
    if (busy) return;
    busy = true;
    error = note = '';
    try {
      await request();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  function save() {
    const id = car.id;
    const input = toSettingInput(f, entry, unit);
    if (input.intervalCustom && input.active && !input.intervalKm && !input.intervalMonths) {
      error = 'Mindestens ein Intervall (Monate oder Strecke) angeben.';
      return;
    }
    run(async () => {
      const data = await api.put(`/api/cars/${id}/maintenance/settings/${entry.type.id}`, input);
      const next = data.types.find(e => e.type.id === entry.type.id);
      onapply(id, data);
      if (next) f = settingForm(next, unit);
      note = 'Gespeichert';
    });
  }

  function saveType() {
    const input = toTypeInput(t, unit, entry.defaultInterval.km);
    if (!input.label) {
      error = 'Bitte eine Bezeichnung angeben.';
      return;
    }
    run(async () => {
      await api.put(`/api/maintenance/types/${entry.type.id}`, input);
      const before = settingForm(entry, unit);
      await onreload();
      f = mergeForm(f, before, settingForm(entry, unit));
      note = 'Gespeichert';
    });
  }

  function removeType() {
    if (!confirm(`Wartungsart „${entry.type.label}“ wirklich löschen?`)) return;
    run(async () => {
      await api.del(`/api/maintenance/types/${entry.type.id}`);
      await onreload();
    });
  }
</script>

<details>
  <summary>
    <span>{entry.type.label}</span>
    <span class="small muted">
      {!entry.interval.active ? 'deaktiviert' : intervalText(entry.interval.km, entry.interval.months, unit) + (entry.interval.custom ? ' (individuell)' : '')}
    </span>
  </summary>
  <div class="body">
    <label class="check"><input type="checkbox" bind:checked={f.active}>Für dieses Fahrzeug aktiv</label>
    <label class="check">
      <input type="checkbox" bind:checked={f.custom}>Eigenes Intervall (Standard: {intervalText(entry.defaultInterval.km, entry.defaultInterval.months, unit)})
    </label>
    {#if f.custom}
      <div class="fgrid">
        <label class="f"><span>Monate (leer = ohne)</span><input type="number" min="1" bind:value={f.months}></label>
        <label class="f"><span>{unit === 'mi' ? 'Meilen' : 'km'} (leer = ohne)</span><input type="number" min="1" bind:value={f.km}></label>
      </div>
    {/if}
    <label class="f">
      <span>Ohne Eintrag{entry.count ? ' (hat Einträge)' : ''}</span>
      <select bind:value={f.unrecorded}>
        <option value="">Fahrzeug-Standard ({UNREC[car.unrecordedDefault || 'none']})</option>
        {#each Object.entries(UNREC) as [k, l]}<option value={k}>{l}</option>{/each}
      </select>
    </label>
    <button type="button" class="btn" style="align-self:flex-start" onclick={save} disabled={busy}>Einstellung speichern</button>
    {#if custom}
      <div class="label">Eigene Art (für alle Fahrzeuge)</div>
      <div class="three">
        <label class="f"><span>Bezeichnung</span><input type="text" bind:value={t.label}></label>
        <label class="f"><span>Monate</span><input type="number" min="1" bind:value={t.months}></label>
        <label class="f"><span>{unit === 'mi' ? 'Meilen' : 'km'}</span><input type="number" min="1" bind:value={t.km}></label>
      </div>
      <div class="row">
        <button type="button" class="btn" onclick={saveType} disabled={busy}>Art speichern</button>
        <button type="button" class="btn danger" onclick={removeType} disabled={busy}>Art löschen</button>
      </div>
    {/if}
    <div class="errline" role="alert">{error}</div>
    {#if note}<span class="chip ok" style="align-self:flex-start">{note}</span>{/if}
  </div>
</details>

<style>
  details { border-bottom: 1px solid var(--line); }
  summary { cursor: pointer; padding: 8px 0; font-weight: 600; }
  summary span + span { margin-left: 8px; font-weight: 400; }
  .body { display: flex; flex-direction: column; gap: 8px; padding: 4px 0 12px; }
</style>
