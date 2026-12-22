<script>
  import { onMount, untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import Dialog from '../../components/Dialog.svelte';
  import RefuelDialog from '../RefuelDialog.svelte';
  import VisitDialog from '../maint/VisitDialog.svelte';
  import TodoDialog from './TodoDialog.svelte';

  // Wird je Anforderung neu aufgebaut.
  let { request } = $props();

  const { kind, carId, todo = null, preTypeId = null } = untrack(() => request);
  const URLS = {
    refuel: `/api/cars/${carId}/refuelings`,
    visit: `/api/cars/${carId}/maintenance`,
    todo: '/api/maintenance/types',
  };

  let car = $state(null);
  let data = $state(null);
  let error = $state('');

  onMount(async () => {
    if (kind === 'menu') return;
    try {
      [car, data] = await Promise.all([api.get(`/api/cars/${carId}`), api.get(URLS[kind])]);
    } catch (e) {
      error = e.message;
    }
  });

  // Nur die eigene Anforderung schließen (das close-Ereignis kommt verzögert).
  function close() {
    if (quick.request === request) quick.close();
  }
</script>

{#if kind === 'menu' || error}
  <Dialog open title={error ? 'Fehler' : 'Schnell erfassen'} onclose={close}>
    {#if error}
      <div class="errline" role="alert">{error}</div>
    {:else}
      <div class="quick">
        <button type="button" class="btn primary" onclick={() => quick.open({ kind: 'refuel', carId })}>Tankung</button>
        <button type="button" class="btn" onclick={() => quick.open({ kind: 'visit', carId })}>Wartung</button>
        <button type="button" class="btn" onclick={() => quick.open({ kind: 'todo', carId })}>Vormerkung</button>
      </div>
    {/if}
    {#snippet actions()}
      <button type="button" class="btn" onclick={close}>Abbrechen</button>
    {/snippet}
  </Dialog>
{:else if car && data}
  {#if kind === 'refuel'}
    <RefuelDialog {car} refuel={null} refuelings={data} onsaved={quick.saved} onclose={close} />
  {:else if kind === 'visit'}
    <VisitDialog {car} overview={data} visit={null} {preTypeId} {todo} onsaved={quick.saved} onclose={close} />
  {:else}
    <TodoDialog {car} {todo} types={data} onsaved={quick.saved} onclose={close} />
  {/if}
{/if}
