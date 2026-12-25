<script>
  import { go, guardLeave } from '../lib/router.svelte.js';
  import { resource } from '../lib/resource.svelte.js';
  import { CAR_TABS, carTab, carTabPath, leaveCarText } from '../lib/garage.js';
  import PageHead from '../components/PageHead.svelte';
  import CarForm from './CarForm.svelte';
  import TiresTab from './car/TiresTab.svelte';
  import EquipmentTab from './car/EquipmentTab.svelte';
  import ValueTab from './car/ValueTab.svelte';
  import VinTab from './car/VinTab.svelte';
  import PlatePhotos from './car/PlatePhotos.svelte';
  import PartsTab from './car/PartsTab.svelte';
  import ShareTab from './car/ShareTab.svelte';
  import { shareLabel } from '../lib/share.js';

  let { id, tab } = $props();

  const isNew = $derived(id === 'new');
  const current = $derived(carTab(id, tab));
  const car = resource(() => (id === 'new' ? null : `/api/cars/${id}`));
  // Mit ungespeicherten Änderungen bleibt das Formular beim Tabwechsel bestehen.
  let dirty = $state(false);
  let vinDirty = $state(false); // ebenso bei FIN und Codes
  // Auf schmalen Bildschirmen den gewählten Tab in den Blick holen (nur quer).
  let tabs = $state();
  $effect(() => {
    current;
    tabs?.querySelector('[aria-selected="true"]')?.scrollIntoView({ inline: 'nearest', block: 'nearest' });
  });

  const unsaved = key => (key === 'details' && dirty) || (key === 'fin' && vinDirty);

  // Gilt für jeden Weg von der Seite: Menü, Zurück, Abmelden, Schließen.
  $effect(() => guardLeave(next => leaveCarText(id, next, { details: dirty, fin: vinDirty })));

  // Speichern unter „Details“ verlässt die Seite.
  const mayLeave = () => !vinDirty || confirm(leaveCarText(id, null, { fin: true }));
</script>

<PageHead
  title={isNew ? 'Fahrzeug anlegen' : car.data ? `${car.data.manufacturer} ${car.data.model}` : 'Fahrzeug'}
  sub={[car.data?.plate, shareLabel(car.data)].filter(Boolean).join(' · ')}
>
  {#if !isNew}<button class="btn" type="button" onclick={() => go(`/cars/${id}/mappe`)}>Fahrzeugmappe</button>{/if}
  <button class="btn" type="button" onclick={() => go('/garage')}>Zurück</button>
</PageHead>

{#if !isNew}
  <div class="tabs" role="tablist" bind:this={tabs}>
    {#each CAR_TABS as [key, label] (key)}
      <button type="button" role="tab" aria-selected={current === key} onclick={() => go(carTabPath(id, key))}>
        {label}{unsaved(key) ? ' •' : ''}
      </button>
    {/each}
  </div>
{/if}

{#if current === 'details' || dirty}
  <div hidden={current !== 'details'}>
    <CarForm {id} ondirty={d => (dirty = d)} {mayLeave} />
  </div>
{/if}

{#if car.data && (current === 'fin' || vinDirty)}
  <div class="stack" hidden={current !== 'fin'}>
    {#key car.data.id}<VinTab car={car.data} blocked={dirty} ondirty={d => (vinDirty = d)} />{/key}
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
  {:else if current === 'teilen'}
    {#key car.data.id}<ShareTab car={car.data} />{/key}
  {:else if current === 'wert'}
    <ValueTab car={car.data} />
  {:else if current === 'fin'}
    {#key car.data.id}<PlatePhotos car={car.data} />{/key}
  {/if}
{/if}

<style>
  .stack:not([hidden]) { display: flex; flex-direction: column; gap: 18px; }
</style>
