<script>
  import { onMount, untrack } from 'svelte';
  import { api, unreachable } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { selectedCarId } from '../../lib/carSelection.svelte.js';
  import Dialog from '../../components/Dialog.svelte';
  import RefuelDialog from '../RefuelDialog.svelte';
  import VisitDialog from '../maint/VisitDialog.svelte';
  import TodoDialog from './TodoDialog.svelte';
  import EntryDialog from '../kosten/EntryDialog.svelte';

  // Wird je Anforderung neu aufgebaut.
  let { request } = $props();

  const { kind, carId, todo = null, preTypeId = null } = untrack(() => request);
  const URLS = {
    refuel: `/api/cars/${carId}/refuelings`,
    visit: `/api/cars/${carId}/maintenance`,
    todo: `/api/cars/${carId}/maintenance/types`,
    event: `/api/cars/${carId}/events`,
    expense: `/api/cars/${carId}/expenses`,
  };

  let car = $state(null);
  let data = $state(null);
  let error = $state('');
  let menuCarId = $state(null); // Menü: aus der beim Öffnen neu geladenen Liste
  const loading = $derived(!error && (kind === 'menu' ? menuCarId === null : !(car && data)));

  onMount(async () => {
    try {
      if (kind === 'menu') {
        const cars = await api.get('/api/cars');
        if (cars.length) menuCarId = selectedCarId(cars);
        else error = 'Noch kein Fahrzeug angelegt.';
        return;
      }
      const list = api.get(URLS[kind]).catch(e => {
        if (kind === 'refuel' && unreachable(e.status)) return [];
        throw e;
      });
      [car, data] = await Promise.all([api.get(`/api/cars/${carId}`), list]);
    } catch (e) {
      error = e.message;
    }
  });

  // Nur die eigene Anforderung schließen (das close-Ereignis kommt verzögert).
  function close() {
    if (quick.request === request) quick.close();
  }
</script>

{#if kind === 'menu' || error || loading}
  <Dialog open title={error ? 'Fehler' : 'Schnell erfassen'} onclose={close}>
    {#if error}
      <div class="errline" role="alert">{error}</div>
    {:else if loading}
      <p class="muted" role="status">Wird geladen …</p>
    {:else}
      <div class="quick">
        <button type="button" class="btn primary" onclick={() => quick.open({ kind: 'refuel', carId: menuCarId })}>Tankung</button>
        <button type="button" class="btn" onclick={() => quick.open({ kind: 'visit', carId: menuCarId })}>Wartung</button>
        <button type="button" class="btn" onclick={() => quick.open({ kind: 'todo', carId: menuCarId })}>Vormerkung</button>
        <button type="button" class="btn" onclick={() => quick.open({ kind: 'event', carId: menuCarId })}>Ereignis</button>
        <button type="button" class="btn" onclick={() => quick.open({ kind: 'expense', carId: menuCarId })}>Sonstige Kosten</button>
      </div>
    {/if}
    {#snippet actions()}
      <button type="button" class="btn" onclick={close}>Abbrechen</button>
    {/snippet}
  </Dialog>
{:else}
  {#if kind === 'refuel'}
    <RefuelDialog {car} refuel={null} refuelings={data} onsaved={quick.saved} onclose={close} />
  {:else if kind === 'visit'}
    <VisitDialog {car} overview={data} visit={null} {preTypeId} {todo} onsaved={quick.saved} onclose={close} />
  {:else if kind === 'event' || kind === 'expense'}
    <EntryDialog {car} {kind} item={null} others={kind === 'expense' ? data : []} onsaved={quick.saved} onclose={close} />
  {:else}
    <TodoDialog {car} {todo} types={data} onsaved={quick.saved} onclose={close} />
  {/if}
{/if}
