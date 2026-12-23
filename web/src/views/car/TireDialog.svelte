<script>
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { TIRE_SEASONS, tireForm, toTireInput } from '../../lib/garage.js';
  import Dialog from '../../components/Dialog.svelte';

  // followUp: Nachfrage nach einem Termin mit neuen Reifen.
  let { car, item, followUp = false, onclose } = $props();

  const unit = untrack(() => car.odoUnit);
  let f = $state(untrack(() => tireForm(item, unit, new Date().toLocaleDateString('sv-SE'))));
  let error = $state('');
  let busy = $state(false);
  let open = $state(true);

  async function run(request) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await request();
      open = false;
      quick.saved();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  function save() {
    const input = toTireInput(f, unit);
    run(() => (item ? api.put(`/api/tires/${item.id}`, input) : api.post(`/api/cars/${car.id}/tires`, input)));
  }

  function remove() {
    if (confirm('Diesen Reifensatz löschen? Die Reifenwechsel behalten ihre Saison.')) run(() => api.del(`/api/tires/${item.id}`));
  }
</script>

<Dialog {open} title={followUp ? 'Neue Reifen eintragen' : item ? 'Reifensatz bearbeiten' : 'Reifensatz anlegen'} onsubmit={save} {onclose}>
  {#if followUp}
    <p class="small" style="margin:0">Der Termin ist gespeichert. Trage für „{item.name}“ DOT und Profil der neuen Reifen ein.</p>
  {/if}
  <div class="fgrid">
    <label class="f"><span class="req">Bezeichnung</span><input type="text" placeholder="z. B. Winterräder" bind:value={f.name}></label>
    <label class="f">
      <span class="req">Saison</span>
      <select bind:value={f.season}>
        {#each Object.entries(TIRE_SEASONS) as [k, l]}<option value={k}>{l}</option>{/each}
      </select>
    </label>
    <label class="f"><span>Dimension</span><input type="text" placeholder="z. B. 205/55 R15 87V" bind:value={f.size}></label>
    <label class="f"><span>Marke / Modell</span><input type="text" bind:value={f.brand}></label>
    <label class="f"><span>DOT (Woche + Jahr)</span><input type="text" inputmode="numeric" maxlength="4" placeholder="z. B. 2319" bind:value={f.dot}></label>
    <label class="f"><span>Profiltiefe (mm)</span><input type="number" min="0" max="30" step="0.1" bind:value={f.treadMm}></label>
    <label class="f"><span>Profil gemessen am</span><input type="date" bind:value={f.treadDate}></label>
    <label class="f"><span>Lagerort</span><input type="text" placeholder="z. B. Keller, Reifenhotel" bind:value={f.storage}></label>
    {#if !followUp}<label class="f"><span>Vor der Erfassung gefahren ({unit === 'mi' ? 'Meilen' : 'km'})</span><input type="number" min="0" step="any" bind:value={f.kmBefore}></label>{/if}
  </div>
  <label class="f"><span>Notizen</span><textarea bind:value={f.notes}></textarea></label>
  <p class="small muted" style="margin:0">{followUp ? "Die Kilometer dieses Satzes zählen ab der Reifenerneuerung neu." : "Die gefahrene Strecke zählt Pistonary über die Reifenwechsel, bei denen dieser Satz montiert wurde."}</p>
  <div class="errline" role="alert">{error}</div>
  {#snippet actions()}
    {#if item && !followUp}<button type="button" class="btn danger left" onclick={remove} disabled={busy}>Löschen</button>{/if}
    <button type="button" class="btn" onclick={() => (open = false)}>{followUp ? 'Überspringen' : 'Abbrechen'}</button>
    <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
  {/snippet}
</Dialog>
