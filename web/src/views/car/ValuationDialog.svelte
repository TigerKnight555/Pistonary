<script>
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { valuationInput } from '../../lib/garage.js';
  import Dialog from '../../components/Dialog.svelte';

  let { car, item, onclose } = $props();

  let f = $state(untrack(() => ({
    date: item?.date ?? new Date().toLocaleDateString('sv-SE'),
    value: item ? item.valueCents / 100 : '',
    source: item?.source ?? '',
  })));
  let error = $state('');
  let busy = $state(false);
  let open = $state(true);

  async function save() {
    if (busy) return;
    busy = true;
    error = '';
    try {
      const input = valuationInput(f);
      if (item) await api.put(`/api/valuations/${item.id}`, input);
      else await api.post(`/api/cars/${car.id}/valuations`, input);
      open = false;
      quick.saved();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }
</script>

<Dialog {open} title={item ? 'Wert bearbeiten' : 'Wert erfassen'} onsubmit={save} {onclose}>
  <div class="fgrid">
    <label class="f"><span class="req">Datum</span><input type="date" bind:value={f.date}></label>
    <label class="f"><span class="req">Wert (€)</span><input type="number" min="0" step="0.01" inputmode="decimal" bind:value={f.value}></label>
  </div>
  <label class="f"><span>Quelle</span><input type="text" placeholder="z. B. Wertgutachten, Schätzung" bind:value={f.source}></label>
  <div class="errline" role="alert">{error}</div>
  {#snippet actions()}
    <button type="button" class="btn" onclick={() => (open = false)}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
  {/snippet}
</Dialog>
