<script>
  import { go } from '../lib/router.svelte.js';
  import { resource } from '../lib/resource.svelte.js';
  import { CAR_TABS, carTab, carTabPath } from '../lib/garage.js';
  import PageHead from '../components/PageHead.svelte';
  import CarForm from './CarForm.svelte';
  import TiresTab from './car/TiresTab.svelte';
  import EquipmentTab from './car/EquipmentTab.svelte';
  import ValueTab from './car/ValueTab.svelte';
  import VinTab from './car/VinTab.svelte';
  import PlatePhotos from './car/PlatePhotos.svelte';
  import PartsTab from './car/PartsTab.svelte';

  let { id, tab } = $props();

  const isNew = $derived(id === 'new');
  const current = $derived(carTab(id, tab));
  const car = resource(() => (id === 'new' ? null : `/api/cars/${id}`));
  // Mit ungespeicherten Änderungen bleibt das Formular beim Tabwechsel bestehen.
  let dirty = $state(false);

  function back() {
    if (dirty && !confirm('Die ungespeicherten Änderungen unter „Details“ verwerfen?')) return;
    go('/garage');
  }
</script>

<PageHead
  title={isNew ? 'Fahrzeug anlegen' : car.data ? `${car.data.manufacturer} ${car.data.model}` : 'Fahrzeug'}
  sub={car.data?.plate ?? ''}
>
  <button class="btn" type="button" onclick={back}>Zurück</button>
</PageHead>

{#if !isNew}
  <div class="tabs" role="tablist">
    {#each CAR_TABS as [key, label] (key)}
      <button type="button" role="tab" aria-selected={current === key} onclick={() => go(carTabPath(id, key))}>
        {label}{key === 'details' && dirty ? ' •' : ''}
      </button>
    {/each}
  </div>
{/if}

{#if current === 'details' || dirty}
  <div hidden={current !== 'details'}>
    <CarForm {id} ondirty={d => (dirty = d)} />
  </div>
{/if}

{#if current !== 'details'}
  {#if !car.data}
    {#if car.error}<div class="errline">{car.error}</div>{:else}<p class="muted">Wird geladen …</p>{/if}
  {:else if current === 'reifen'}
    <TiresTab car={car.data} />
  {:else if current === 'ausstattung'}
    <EquipmentTab car={car.data} />
  {:else if current === 'teile'}
    {#key car.data.id}<PartsTab car={car.data} />{/key}
  {:else if current === 'wert'}
    <ValueTab car={car.data} />
  {:else}
    <VinTab car={car.data} blocked={dirty} />
    {#key car.data.id}<PlatePhotos car={car.data} />{/key}
  {/if}
{/if}
