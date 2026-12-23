<script>
  import { num, ps2kw } from '../../lib/format.js';
  import { shareLabel } from '../../lib/share.js';
  import { carImageUrl } from '../../lib/image.js';
  import CarImage from '../../components/CarImage.svelte';
  import { odometer, stepCar, swipeStep } from '../../lib/dashboard.js';

  // mileageKm = null, solange der Stand unbekannt ist.
  let { cars, car, mileageKm, onpick } = $props();

  const many = $derived(cars.length > 1);
  const unit = $derived(car.odoUnit === 'mi' ? 'mi' : 'km');
  const odo = $derived(mileageKm == null ? null : odometer(mileageKm, unit));
  const name = c => `${c.manufacturer} ${c.model}`;
  const step = d => onpick(stepCar(cars, car.id, d));

  let start = null;
  function down(e) {
    start = many && e.pointerType === 'touch' ? { x: e.clientX, y: e.clientY, id: e.pointerId } : null;
  }
  function up(e) {
    if (!start || e.pointerId !== start.id) return;
    const d = swipeStep(e.clientX - start.x, e.clientY - start.y);
    start = null;
    if (d) step(d);
  }
</script>

<section aria-label="Fahrzeug">
  <div class="hero">
    {#if many}<button type="button" class="icon-btn" aria-label="Vorheriges Fahrzeug" onclick={() => step(-1)}>◀</button>{:else}<span></span>{/if}
    <!-- Wischen ist eine Zusatzbedienung; die Tasten darunter und daneben bleiben. -->
    <div class="carcard" role="presentation" onpointerdown={down} onpointerup={up} onpointercancel={() => (start = null)}>
      <CarImage src={carImageUrl(car)} alt={name(car)} />
      <div style="display:flex;flex-direction:column;gap:8px">
        <h2>{name(car)}</h2>
        <div class="row">
          {#if car.plate}<span class="plate">{car.plate}</span>{/if}
          <span class="chip">{car.year ?? '–'}</span>
          <span class="chip">{car.powerPs == null ? '–' : `${num(car.powerPs)} PS / ${num(ps2kw(car.powerPs))} kW`}</span>
          {#if car.fuel}<span class="chip">{car.fuel}</span>{/if}
          {#if shareLabel(car)}<span class="chip" style="white-space:normal">{shareLabel(car)}</span>{/if}
        </div>
        <div>
          <div class="label">Aktueller Stand</div>
          {#if odo}
            <span class="odo" role="img" aria-label={odo.label}>
              {#each odo.digits as d, i (i)}<b>{d}</b>{/each}<span class="small muted" style="margin-left:4px;align-self:end">{unit}</span>
            </span>
          {:else}
            <span class="muted">–</span>
          {/if}
        </div>
      </div>
    </div>
    {#if many}<button type="button" class="icon-btn" aria-label="Nächstes Fahrzeug" onclick={() => step(1)}>▶</button>{:else}<span></span>{/if}
  </div>
  {#if many}
    <div class="dots">
      {#each cars as c (c.id)}
        <button type="button" aria-label={name(c)} aria-current={c.id === car.id} onclick={() => onpick(c.id)}></button>
      {/each}
    </div>
    <div class="hint only-narrow">← Wischen, um das Auto zu wechseln →</div>
  {/if}
</section>
