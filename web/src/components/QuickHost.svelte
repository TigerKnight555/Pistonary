<script>
  import { onDestroy } from 'svelte';
  import { api } from '../lib/api.js';
  import { route } from '../lib/router.svelte.js';
  import { quick } from '../lib/quick.svelte.js';
  import { selectedCarId } from '../lib/carSelection.svelte.js';
  import QuickDialog from '../views/dash/QuickDialog.svelte';

  // Schnellerfassungs-Knopf (nur schmale Bildschirme, siehe .fab) und die Dialoge dazu.
  let cars = $state([]);
  let seq = 0;

  // Seitenwechsel: offenen Dialog schließen; Fahrzeuge können dazugekommen sein.
  $effect(() => {
    void route.path;
    quick.close();
    const s = ++seq;
    api.get('/api/cars').then(
      list => {
        if (s === seq) cars = list;
      },
      () => {}, // die Seite selbst zeigt den Fehler
    );
  });
  onDestroy(quick.close);
</script>

{#if cars.length}
  <button type="button" class="fab" aria-label="Schnell erfassen" onclick={() => quick.open({ kind: 'menu', carId: selectedCarId(cars) })}>+</button>
{/if}
{#if quick.request}
  {#key quick.request}<QuickDialog request={quick.request} />{/key}
{/if}
