<script>
  import { onMount } from 'svelte';
  import { api } from '../lib/api.js';
  import { go, route } from '../lib/router.svelte.js';
  import { num, eur, fdate, mileageLabelMi, MI } from '../lib/format.js';
  import PageHead from '../components/PageHead.svelte';
  import FuelChart from '../components/FuelChart.svelte';
  import RefuelDialog from './RefuelDialog.svelte';
  import CsvImportDialog from './CsvImportDialog.svelte';

  const VIEWS = {
    cons: ['Verbrauch', 'L/100 km', '#8e44ad'],
    cost: ['Kosten je 100 km', '€/100 km', '#2f8a4f'],
    ppl: ['Literpreis', '€/L', '#d6336c'],
    mileage: ['Kilometerstand', 'km', '#d9822b'],
    price: ['Tankbetrag', '€', '#1f7a8c'],
    amount: ['Menge', 'L', '#2b6cb0'],
  };
  const RANGES = { month: 'Letzter Monat', ytd: 'Seit Jahresbeginn', year: 'Letzte 12 Monate', all: 'Gesamt' };
  const STORE_KEY = 'pistonary.tankbuch.car';

  const store = {
    get() {
      try {
        return localStorage.getItem(STORE_KEY);
      } catch {
        return null;
      }
    },
    set(v) {
      try {
        localStorage.setItem(STORE_KEY, String(v));
      } catch {
        // ohne Speicher läuft alles weiter, nur ohne Merken
      }
    },
  };

  let cars = $state([]);
  let loaded = $state(false);
  let error = $state('');
  let listError = $state('');
  let statsError = $state('');
  let notice = $state('');
  let refuelings = $state([]);
  // Statistik samt Ansicht, zu der sie geladen wurde: { data, view }
  let loadedStats = $state(null);
  const stats = $derived(loadedStats?.data ?? null);
  const shownView = $derived(loadedStats?.view ?? view);
  let version = $state(0);

  let view = $state('cons');
  let range = $state('year');
  let chartType = $state('line');

  let fFrom = $state('');
  let fTo = $state('');
  let fType = $state('');
  let sortKey = $state('date');
  let sortDir = $state(-1);
  let page = $state(0);
  let pageSize = $state(10);

  // null = geschlossen, {r} = Dialog (r = Tankung oder null für neu), 'csv' = Import
  let dlg = $state(null);

  const routeId = $derived(Number(route.path.match(/^\/tankbuch\/(\d+)$/)?.[1]) || null);
  const carId = $derived.by(() => {
    if (!cars.length) return null;
    const has = id => cars.some(c => c.id === id);
    if (routeId && has(routeId)) return routeId;
    const saved = Number(store.get());
    if (saved && has(saved)) return saved;
    return cars[0].id;
  });
  const car = $derived(cars.find(c => c.id === carId) ?? null);
  const unit = $derived(car?.odoUnit === 'mi' ? 'mi' : 'km');

  onMount(async () => {
    try {
      cars = await api.get('/api/cars');
    } catch (e) {
      error = e.message;
    }
    loaded = true;
  });

  $effect(() => {
    if (carId != null) store.set(carId);
  });

  // Fahrzeugwechsel (Auswahl, Zurück-Knopf, Hash): nichts vom alten Fahrzeug stehen lassen.
  let shownCar = null;
  $effect.pre(() => {
    const id = carId;
    if (id === shownCar) return;
    shownCar = id;
    refuelings = [];
    loadedStats = null;
    dlg = null;
    page = 0;
    error = listError = statsError = notice = '';
  });

  // Laufende Nummern: Antworten überholter Anfragen werden verworfen.
  let listSeq = 0;
  let statsSeq = 0;
  async function loadList(id) {
    const seq = ++listSeq;
    try {
      const rows = await api.get(`/api/cars/${id}/refuelings`);
      if (seq !== listSeq) return;
      refuelings = rows;
      listError = '';
    } catch (e) {
      if (seq === listSeq) listError = e.message;
    }
  }
  async function loadStats(id, v, r) {
    const seq = ++statsSeq;
    try {
      const data = await api.get(`/api/cars/${id}/fuel/stats?view=${v}&range=${r}`);
      if (seq !== statsSeq) return;
      loadedStats = { data, view: v };
      statsError = '';
    } catch (e) {
      if (seq === statsSeq) statsError = e.message;
    }
  }

  $effect(() => {
    const id = carId;
    void version;
    if (id != null) loadList(id);
  });
  $effect(() => {
    const id = carId;
    const v = view;
    const r = range;
    void version;
    if (id != null) loadStats(id, v, r);
  });

  function pickCar(e) {
    go(`/tankbuch/${Number(e.currentTarget.value)}`);
  }

  function saved() {
    dlg = null;
    version++;
  }
  function imported(n) {
    dlg = null;
    notice = `${n} ${n === 1 ? 'Tankung' : 'Tankungen'} importiert.`;
    version++;
  }
  function openEdit(id) {
    const r = refuelings.find(x => x.id === id);
    if (r) dlg = { r };
  }

  // Diagramm: Ansicht und Einheit gehören zu den geladenen Daten, nicht zur gerade gewählten.
  const meta = $derived(VIEWS[shownView]);
  const miles = $derived(shownView === 'mileage' && unit === 'mi');
  const chartUnit = $derived(miles ? 'mi' : meta[1]);
  const decimals = $derived(shownView === 'ppl' ? 3 : shownView === 'mileage' ? 0 : 2);
  const points = $derived(
    (stats?.points ?? []).map(p => (miles ? { ...p, value: p.value / MI } : p)),
  );
  const oddCount = $derived(points.filter(p => p.odd).length);
  const hasPartialPoints = $derived(shownView !== 'cons' && shownView !== 'cost' && points.some(p => p.partialCount > 0));
  const avg = $derived(miles && stats?.avg != null ? stats.avg / MI : (stats?.avg ?? null));
  const avgLabel = $derived(miles ? mileageLabelMi(stats?.avgPerPeriodKm, stats?.period) : (stats?.avgLabel ?? ''));
  const avgText = $derived(avgLabel || (avg != null ? `Ø ${num(avg, decimals)} ${chartUnit}` : ''));

  // Liste
  const rows = $derived.by(() => {
    const keyOf = {
      date: r => r.date + String(Math.round(r.mileageKm)).padStart(9, '0'),
      price: r => r.priceCents,
      liters: r => r.liters,
      km: r => r.mileageKm,
    }[sortKey];
    return refuelings
      .filter(r => (!fFrom || r.date >= fFrom) && (!fTo || r.date <= fTo) && (!fType || (fType === 'part') === r.partial))
      .sort((a, b) => {
        const x = keyOf(a);
        const y = keyOf(b);
        return (x < y ? -1 : x > y ? 1 : 0) * sortDir || b.id - a.id;
      });
  });
  const pages = $derived(Math.max(1, Math.ceil(rows.length / pageSize)));
  const pg = $derived(Math.min(page, pages - 1));
  const slice = $derived(rows.slice(pg * pageSize, pg * pageSize + pageSize));
  const filtering = $derived(!!(fFrom || fTo || fType));

  function sortBy(k) {
    if (sortKey === k) sortDir = -sortDir;
    else {
      sortKey = k;
      sortDir = k === 'date' ? -1 : 1;
    }
    page = 0;
  }
  const arrow = k => (sortKey === k ? (sortDir > 0 ? ' ▲' : ' ▼') : '');
  function resetFilter() {
    fFrom = fTo = fType = '';
    page = 0;
  }
  const odo = km => num(unit === 'mi' ? km / MI : km, 0);
  const ppl = r => num(r.priceCents / 100 / r.liters, 3);
  const stationTop = $derived((stats?.stations ?? []).slice(0, 5));
  const kmPerDay = $derived(stats ? (unit === 'mi' ? stats.kmPerDay / MI : stats.kmPerDay) : null);
</script>

<PageHead title="Tankbuch" sub={car ? `${car.manufacturer} ${car.model}` : ''}>
  {#if car}
    <button class="btn primary" type="button" onclick={() => (dlg = { r: null })}>Tankung erfassen</button>
    <button class="btn" type="button" onclick={() => (dlg = 'csv')}>CSV importieren</button>
    <a class="btn" href="/api/cars/{car.id}/refuelings.csv" download>CSV exportieren</a>
  {/if}
</PageHead>

{#if error || listError || statsError}<div class="errline">{error || listError || statsError}</div>{/if}

{#if !loaded}
  <p class="muted">Wird geladen …</p>
{:else if !car}
  <div class="empty">
    Du hast noch kein Fahrzeug. Lege zuerst eines an, dann kannst du Tankungen erfassen.
    <div style="margin-top:12px"><button class="btn primary" type="button" onclick={() => go('/cars/new')}>Fahrzeug hinzufügen</button></div>
  </div>
{:else}
  <div class="tb">
    {#if cars.length > 1}
      <label class="f" style="max-width:320px">
        <span>Fahrzeug</span>
        <select value={car.id} onchange={pickCar}>
          {#each cars as c (c.id)}<option value={c.id}>{c.manufacturer} {c.model}{c.plate ? ` (${c.plate})` : ''}</option>{/each}
        </select>
      </label>
    {/if}

    {#if notice}<div class="row"><span class="chip ok">{notice}</span></div>{/if}

    <div class="row">
      <span class="chip">Ø Verbrauch: <strong>{stats?.consumption != null ? `${num(stats.consumption, 2)} L/100 km` : '–'}</strong></span>
      <span class="chip">Ø Kosten: <strong>{stats?.costPer100 != null ? `${num(stats.costPer100, 2)} €/100 km` : '–'}</strong></span>
      <span class="chip">Fahrleistung: <strong>{kmPerDay != null && kmPerDay > 0 ? `${num(kmPerDay, 1)} ${unit}/Tag` : '–'}</strong></span>
    </div>

    <section class="card">
      <header>
        <h2>Tankstatistik</h2>
        <div class="row">
          <select aria-label="Zeitraum" style="width:auto" bind:value={range}>
            {#each Object.entries(RANGES) as [k, l]}<option value={k}>{l}</option>{/each}
          </select>
          <div class="seg">
            <button type="button" aria-pressed={chartType === 'line'} onclick={() => (chartType = 'line')}>Linie</button>
            <button type="button" aria-pressed={chartType === 'bar'} onclick={() => (chartType = 'bar')}>Balken</button>
          </div>
        </div>
      </header>
      <div class="row" style="margin-bottom:10px">
        {#each Object.entries(VIEWS) as [k, v]}
          <button
            type="button" class="chip" style={k === view ? `background:${v[2]};color:#fff;border-color:${v[2]}` : ''}
            aria-pressed={k === view} onclick={() => (view = k)}
          >{v[0]}</button>
        {/each}
      </div>
      {#if !stats}
        <div class="empty">Wird geladen …</div>
      {:else if refuelings.length === 0}
        <div class="empty">Noch keine Tankungen. Erfasse die erste Tankung oder importiere eine CSV-Datei.</div>
      {:else if points.length === 0}
        <div class="empty">
          {shownView === 'cons' || shownView === 'cost'
            ? 'Zu wenige Daten. Für den Verbrauch braucht es mindestens zwei Volltankungen in diesem Zeitraum.'
            : 'Keine Tankungen in diesem Zeitraum.'}
        </div>
      {:else}
        <FuelChart
          {points} type={chartType} color={meta[2]} {avg} {avgLabel}
          view={shownView} unit={chartUnit} {decimals} onpick={openEdit}
        />
        {#if oddCount}
          <p class="small" style="margin:6px 0 0;color:var(--bad)">
            {oddCount} auffällige {oddCount === 1 ? 'Wert' : 'Werte'} (rot markiert): Vielleicht wurde eine Teiltankung nicht markiert oder eine Tankung vergessen. Punkt antippen zum Prüfen.
          </p>
        {/if}
        {#if hasPartialPoints}
          <p class="small muted" style="margin:6px 0 0">Gestrichelte Punkte sind Teiltankungen.</p>
        {:else if shownView === 'cons' || shownView === 'cost'}
          <p class="small muted" style="margin:6px 0 0">Verbrauch wird von Volltankung zu Volltankung gerechnet. Teiltankungen zählen zur nächsten Volltankung.</p>
        {/if}
        <div class="row small muted" style="justify-content:space-between;margin-top:6px">
          <span>{points.length} Werte · {fdate(points[0].date)} bis {fdate(points[points.length - 1].date)}</span>
          <span class="num">{avgText}</span>
        </div>
      {/if}
    </section>

    <section class="card">
      <header><h2>Tankstellen-Vergleich</h2></header>
      {#if stationTop.length}
        <div class="tablewrap">
          <table>
            <thead><tr><th>Tankstelle</th><th class="n">Tankungen</th><th class="n">Ø €/L</th></tr></thead>
            <tbody>
              {#each stationTop as s, i (s.station)}
                <tr style="cursor:default">
                  <td>{#if i === 0}<span class="chip ok">günstigste</span>{' '}{/if}{s.station}</td>
                  <td class="n">{s.count}</td>
                  <td class="n">{num(s.avgPricePerLiter, 3)}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
      {:else}
        <div class="empty">Trage bei Tankungen die Tankstelle ein, dann siehst du hier, wo du am günstigsten tankst.</div>
      {/if}
    </section>

    <section class="card">
      <header><h2>Tankungen</h2><span class="small muted">{refuelings.length} insgesamt</span></header>
      <div class="fgrid" style="margin-bottom:12px;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));align-items:end">
        <label class="f"><span>Von</span><input type="date" bind:value={fFrom} onchange={() => (page = 0)}></label>
        <label class="f"><span>Bis</span><input type="date" bind:value={fTo} onchange={() => (page = 0)}></label>
        <label class="f">
          <span>Typ</span>
          <select bind:value={fType} onchange={() => (page = 0)}>
            <option value="">Alle</option><option value="full">Volltankung</option><option value="part">Teiltankung</option>
          </select>
        </label>
        {#if filtering}<button type="button" class="btn ghost" onclick={resetFilter}>Filter zurücksetzen</button>{/if}
      </div>

      {#if !rows.length}
        <div class="empty">{refuelings.length ? 'Keine Tankung passt zum Filter.' : 'Noch keine Tankung erfasst.'}</div>
      {:else}
        <div class="only-wide tablewrap">
          <table>
            <thead>
              <tr>
                <th><button type="button" onclick={() => sortBy('date')}>Datum{arrow('date')}</button></th>
                <th class="n"><button type="button" onclick={() => sortBy('liters')}>Liter{arrow('liters')}</button></th>
                <th class="n"><button type="button" onclick={() => sortBy('price')}>Preis{arrow('price')}</button></th>
                <th class="n">€/L</th>
                <th class="n"><button type="button" onclick={() => sortBy('km')}>Kilometerstand{arrow('km')}</button></th>
                <th>Typ</th><th>Sorte</th><th>Tankstelle</th>
              </tr>
            </thead>
            <tbody>
              {#each slice as r (r.id)}
                <tr onclick={() => (dlg = { r })}>
                  <td>{fdate(r.date)}</td>
                  <td class="n">{num(r.liters, 2)}</td>
                  <td class="n">{eur(r.priceCents)}</td>
                  <td class="n">{ppl(r)}</td>
                  <td class="n">{odo(r.mileageKm)} {unit}</td>
                  <td>
                    <span class="chip">{r.partial ? 'Teil' : 'Voll'}</span>
                    {#if r.missed}<span class="chip soon" title="Tankung davor nicht erfasst">Lücke</span>{/if}
                  </td>
                  <td>{r.grade || '–'}</td>
                  <td>{r.station || '–'}</td>
                </tr>
              {/each}
            </tbody>
          </table>
        </div>
        <div class="only-narrow swl">
          {#each slice as r (r.id)}
            <button type="button" class="rcard" onclick={() => (dlg = { r })}>
              <span class="top"><strong>{fdate(r.date)}</strong><span class="chip num">{eur(r.priceCents)}</span></span>
              <span class="small muted num">
                {num(r.liters, 2)} L · {ppl(r)} €/L · {odo(r.mileageKm)} {unit} · {r.partial ? 'Teiltankung' : 'Volltankung'}{r.missed ? ' · Lücke' : ''}{r.grade ? ` · ${r.grade}` : ''}{r.station ? ` · ${r.station}` : ''}
              </span>
            </button>
          {/each}
          <div class="hint">Antippen zum Bearbeiten</div>
        </div>
        <div class="pager">
          <span class="muted">{pg * pageSize + 1}–{Math.min(rows.length, pg * pageSize + pageSize)} von {rows.length}</span>
          <div class="row">
            <select aria-label="Einträge pro Seite" style="width:auto" bind:value={pageSize} onchange={() => (page = 0)}>
              {#each [10, 25, 50] as n}<option value={n}>{n}</option>{/each}
            </select>
            <button type="button" class="btn" disabled={pg <= 0} onclick={() => (page = pg - 1)}>Zurück</button>
            <button type="button" class="btn" disabled={pg >= pages - 1} onclick={() => (page = pg + 1)}>Weiter</button>
          </div>
        </div>
      {/if}
    </section>
  </div>

  {#if dlg === 'csv'}
    <CsvImportDialog {car} onimported={imported} onclose={() => (dlg = null)} />
  {:else if dlg}
    {#key dlg.r?.id ?? 'new'}
      <RefuelDialog {car} refuel={dlg.r} {refuelings} onsaved={saved} onclose={() => (dlg = null)} />
    {/key}
  {/if}
{/if}

<style>
  .tb { display: flex; flex-direction: column; gap: 18px; }
  .rcard {
    display: flex; flex-direction: column; gap: 4px; width: 100%; text-align: left; cursor: pointer;
    background: var(--surface); color: inherit; border: 1px solid var(--line); border-radius: var(--r); padding: 12px 14px;
  }
  button.chip { cursor: pointer; font-family: inherit; color: inherit; }
  .rcard:hover { border-color: var(--brand); }
  .rcard .top { display: flex; justify-content: space-between; gap: 8px; align-items: center; }
</style>
