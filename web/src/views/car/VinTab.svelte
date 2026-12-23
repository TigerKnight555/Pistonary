<script>
  import { onDestroy, untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { fdate } from '../../lib/format.js';
  import { toForm, toInput } from '../../lib/carform.js';
  import { cleanVin, vinInfo, vinRows, vinApplyPlan, vinDiffs } from '../../lib/vin.js';
  import { isMember } from '../../lib/share.js';

  // blocked: unter „Details“ liegen ungespeicherte Änderungen; Speichern hier
  // würde beim nächsten Speichern dort wieder überschrieben.
  let { car, blocked, ondirty } = $props();

  const KEYS = ['vin', 'modelCode', 'engineCode', 'colorCode', 'colorName'];
  const pick = c => Object.fromEntries(KEYS.map(k => [k, c[k] ?? '']));

  let f = $state(untrack(() => pick(car)));
  let error = $state('');
  let note = $state('');
  let busy = $state(false);
  const member = $derived(isMember(car));
  let preview = $state(false);

  const changed = $derived(KEYS.some(k => (k === 'vin' ? cleanVin(f[k]) : f[k].trim()) !== car[k]));
  // Ungespeicherte Eingaben halten den Tab beim Wechsel am Leben.
  $effect(() => ondirty?.(changed));
  onDestroy(() => ondirty?.(false));
  const info = $derived(f.vin.trim() ? vinInfo(f.vin, car.year) : null);
  const plan = $derived(vinApplyPlan(car, car.vinData));
  const diffs = $derived(vinDiffs(car, car.vinData));

  async function run(request, done) {
    if (busy) return;
    busy = true;
    error = note = '';
    try {
      const saved = await request();
      f = pick(saved);
      note = done;
      preview = false;
      quick.saved();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  // Auf dem frisch geladenen Fahrzeug aufsetzen, damit nur die genannten Felder wechseln.
  async function update(patch) {
    const fresh = await api.get(`/api/cars/${car.id}`);
    return api.put(`/api/cars/${car.id}`, { ...toInput(toForm(fresh), fresh), ...patch(fresh) });
  }

  function save(e) {
    e.preventDefault();
    run(() => update(() => $state.snapshot(f)), 'Gespeichert.');
  }
  const lookup = () => run(() => api.post(`/api/cars/${car.id}/vin/lookup`), 'Daten abgerufen.');
  const apply = () =>
    run(() => update(fresh => Object.fromEntries(vinApplyPlan(fresh, fresh.vinData).map(x => [x.key, x.value]))), 'Übernommen.');
</script>

{#if blocked}
  <div class="warnline">Unter „Details“ sind Änderungen noch nicht gespeichert. Speichere sie zuerst, dann lässt sich hier etwas ändern.</div>
{/if}

<form class="card" style="display:flex;flex-direction:column;gap:12px" novalidate onsubmit={save}>
  <h2>FIN und Codes</h2>
  {#if member}<p class="small muted" style="margin:0">Die FIN-Daten kann nur {car.ownerName} ändern.</p>{/if}
  <label class="f">
    <span>Fahrzeug-Identifizierungsnummer (FIN)</span>
    <input type="text" readonly={member} maxlength="30" autocapitalize="characters" spellcheck="false" style="text-transform:uppercase" bind:value={f.vin}>
  </label>
  {#if info}
    {#if !info.ok}
      <p class="small muted" style="margin:0">{info.msg} Ältere Fahrgestellnummern können kürzer sein.</p>
    {:else}
      <p class="small muted" style="margin:0">
        Herkunft laut erstem Zeichen: {info.region}{info.maker ? `, Hersteller vermutlich ${info.maker}` : ''}.
        {#if info.year}Modelljahr möglicherweise {info.year}{info.northAmerica ? '' : ' (außerhalb Nordamerikas oft nicht kodiert)'}.{/if}
        {#if info.check}
          Prüfziffer passt.
        {:else if info.northAmerica}
          Prüfziffer passt nicht (erwartet {info.expected}), bitte auf Tippfehler prüfen.
        {:else}
          Prüfziffer passt nicht; außerhalb Nordamerikas ist sie nicht vorgeschrieben.
        {/if}
      </p>
    {/if}
  {/if}
  <div class="fgrid">
    <label class="f"><span>Modellcode</span><input type="text" maxlength="60" readonly={member} bind:value={f.modelCode}></label>
    <label class="f"><span>Motorcode</span><input type="text" maxlength="60" readonly={member} bind:value={f.engineCode}></label>
    <label class="f"><span>Farbcode</span><input type="text" maxlength="60" readonly={member} bind:value={f.colorCode}></label>
    <label class="f"><span>Farbname</span><input type="text" maxlength="60" readonly={member} bind:value={f.colorName}></label>
  </div>
  {#if !member}<div><button type="submit" class="btn primary" disabled={busy || blocked}>Speichern</button></div>{/if}
</form>

<div class="errline" role="alert">{error}</div>
{#if note}<p class="small muted" role="status" style="margin:0">{note}</p>{/if}

<section class="card">
  <header>
    <div>
      <h2>Fahrzeugdaten laut FIN</h2>
      {#if car.vinFetchedAt}<div class="small muted">Quelle: NHTSA · abgerufen am {fdate(car.vinFetchedAt)}</div>{/if}
    </div>
  </header>
  <p class="small muted">
    Beim Abfragen werden die gespeicherte FIN und das Baujahr an die US-Verkehrsbehörde NHTSA gesendet (vpic.nhtsa.dot.gov).
    Sie kennt vor allem Fahrzeuge für den US-Markt; europäische Modelle liefern oft wenig. Teilenummern gibt es dort nicht.
  </p>
  {#if !member}
    <button type="button" class="btn" disabled={busy || blocked || changed || !vinInfo(car.vin).ok} onclick={lookup}>
      {busy ? 'Bitte warten …' : 'Bei der NHTSA abfragen'}
    </button>
  {/if}
  {#if changed}<p class="small muted">Erst speichern, dann abfragen.</p>{/if}

  {#if car.vinData}
    <dl class="kv" style="max-width:640px;font-size:.95rem;margin-top:14px">
      {#each vinRows(car.vinData) as [k, v]}<dt>{k}</dt><dd>{v}</dd>{/each}
    </dl>
    {#each diffs as d}<div class="remain soon">{d}</div>{/each}
    {#if car.vinData.ErrorText}<p class="small muted">Meldung der NHTSA: {car.vinData.ErrorText}</p>{/if}
    {#if member}
      <!-- Übernehmen ändert die Stammdaten: nur der Besitzer. -->
    {:else if !plan.length}
      <p class="small muted" style="margin-bottom:0">Nichts zu übernehmen: die passenden Felder sind schon ausgefüllt.</p>
    {:else if !preview}
      <button type="button" class="btn" disabled={busy || blocked || changed} onclick={() => (preview = true)}>Leere Felder übernehmen …</button>
    {:else}
      <div class="label" style="margin:10px 0 6px">Das wird eingetragen</div>
      <dl class="kv" style="max-width:480px">
        {#each plan as x (x.key)}<dt>{x.label}</dt><dd>{x.value}</dd>{/each}
      </dl>
      <div class="row" style="margin-top:8px">
        <button type="button" class="btn primary" disabled={busy || blocked || changed} onclick={apply}>Übernehmen</button>
        <button type="button" class="btn" onclick={() => (preview = false)}>Abbrechen</button>
      </div>
    {/if}
  {/if}
</section>
