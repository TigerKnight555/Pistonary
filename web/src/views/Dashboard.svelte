<script>
  import { go } from '../lib/router.svelte.js';
  import { quick } from '../lib/quick.svelte.js';
  import { carSelection } from '../lib/carSelection.svelte.js';
  import { resource } from '../lib/resource.svelte.js';
  import PageHead from '../components/PageHead.svelte';
  import BackupBanner from './dash/BackupBanner.svelte';
  import Hero from './dash/Hero.svelte';
  import NextCard from './dash/NextCard.svelte';
  import TodoCard from './dash/TodoCard.svelte';
  import StatusCard from './dash/StatusCard.svelte';
  import CostCard from './dash/CostCard.svelte';
  import RecentCard from './dash/RecentCard.svelte';
  import TireCard from './dash/TireCard.svelte';
  import ShopCard from './dash/ShopCard.svelte';

  let { user } = $props();

  const today = new Date().toLocaleDateString('sv-SE');
  const sel = carSelection('dashboard');
  const car = $derived(sel.car);
  let months = $state(0);

  // Jede Karte lädt für sich: ein Fehler lässt die übrigen stehen.
  const of = path => () => (sel.carId == null ? null : `/api/cars/${sel.carId}/${path()}`);
  const overview = resource(of(() => 'maintenance'));
  const todos = resource(of(() => 'todos'));
  const costs = resource(of(() => `costs?months=${months}`));
  const refuelings = resource(of(() => 'refuelings'));
  const tires = resource(of(() => 'tires'));

  const index = $derived(sel.cars.findIndex(c => c.id === sel.carId));
</script>

<PageHead
  title="Willkommen zurück, {user.name}"
  sub={sel.cars.length > 1 ? `Fahrzeug ${index + 1} von ${sel.cars.length}` : ''}
/>

{#if user.isAdmin}<BackupBanner />{/if}
{#if sel.error}<div class="errline">{sel.error}</div>{/if}

{#if !sel.loaded}
  <p class="muted">Wird geladen …</p>
{:else if !car}
  {#if !sel.error}
    <div class="card empty">
      <h2 style="margin-bottom:8px">Noch kein Fahrzeug</h2>
      <p>Lege dein erstes Auto an, dann kannst du Tankungen und Wartungen erfassen.</p>
      <button type="button" class="btn primary" onclick={() => go('/cars/new')}>Erstes Fahrzeug anlegen</button>
    </div>
  {/if}
{:else}
  <div class="dash">
    <Hero cars={sel.cars} {car} mileageKm={overview.data?.currentMileageKm ?? null} onpick={sel.pick} />
    <div class="row">
      <button type="button" class="btn primary" onclick={() => quick.open({ kind: 'refuel', carId: car.id })}>+ Neue Tankung</button>
      <button type="button" class="btn" onclick={() => quick.open({ kind: 'visit', carId: car.id })}>+ Wartung erfassen</button>
    </div>
    <div class="grid2">
      <div class="col">
        <NextCard {car} overview={overview.data} error={overview.error} {today} />
        <TodoCard {car} todos={todos.data} error={todos.error} {today} />
        <TireCard {car} tires={tires.data} error={tires.error} />
        {#key car.id}<ShopCard {car} overview={overview.data} todos={todos.data} />{/key}
      </div>
      <div class="col">
        <StatusCard {car} overview={overview.data} error={overview.error} />
        <CostCard {car} costs={costs.data} error={costs.error} bind:months />
        <RecentCard {car} refuelings={refuelings.data} error={refuelings.error} />
      </div>
    </div>
  </div>
{/if}

<style>
  .dash, .col { display: flex; flex-direction: column; gap: 18px; min-width: 0; }
</style>
