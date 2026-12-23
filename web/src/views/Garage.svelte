<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { go } from '../lib/router.svelte.js';
  import { carImageUrl } from '../lib/image.js';
  import CarImage from '../components/CarImage.svelte';
  import { powerText, fuelColor } from '../lib/format.js';
  import PageHead from '../components/PageHead.svelte';
  import { shareLabel } from '../lib/share.js';

  let cars = $state([]);
  let error = $state('');

  onMount(async () => {
    try {
      cars = await api.get('/api/cars');
    } catch (e) {
      error = e.message;
    }
  });
</script>

<PageHead title="Meine Garage" sub={`${cars.length} ${cars.length === 1 ? 'Fahrzeug' : 'Fahrzeuge'}`}>
  <a class="btn" href="/api/export" download title="Alle eigenen Daten als JSON-Datei (ohne Bilder und ohne Fahrzeuge, die mit dir geteilt sind)">Meine Daten exportieren</a>
</PageHead>
{#if error}<div class="errline">{error}</div>{/if}
<div class="cars">
  {#each cars as c (c.id)}
    <button class="carbox" onclick={() => go(`/cars/${c.id}`)}>
      <CarImage src={carImageUrl(c)} alt="{c.manufacturer} {c.model}" lazy />
      <div>
        <h3>{c.manufacturer} {c.model}</h3>
        {#if c.plate}<span class="plate" style="margin-top:6px">{c.plate}</span>{/if}
      </div>
      <div class="row">
        <span class="chip">{c.year ?? '–'}</span>
        {#if c.powerPs != null}<span class="chip">{powerText(c)}</span>{/if}
        {#if c.fuel}<span class="chip" style="color:{fuelColor(c.fuel)}">{c.fuel}</span>{/if}
        {#if shareLabel(c)}<span class="chip share">{shareLabel(c)}</span>{/if}
      </div>
    </button>
  {/each}
  <button class="carbox add" onclick={() => go('/cars/new')}>+ Fahrzeug hinzufügen</button>
</div>

<style>
  .share { white-space: normal; overflow-wrap: anywhere; }
</style>
