<script>
  import { num, fdate } from '../lib/format.js';

  // points: [{date, value, refuelingId, odd, partialCount}], type: 'line' | 'bar'
  let { points, type, color, avg, avgLabel, view, unit, decimals = 2, onpick } = $props();

  // Auf schmalen Bildschirmen so breit wie der Platz, sonst schrumpft die Schrift mit.
  let width = $state(640);
  const W = $derived(Math.min(640, Math.max(260, width || 640)));
  const H = $derived(W < 480 ? 200 : 230);
  const L = $derived(W < 480 ? 42 : 52);
  const R = 14, T = 14, B = 28;
  const iw = $derived(W - L - R);
  const ih = $derived(H - T - B);

  function niceStep(r) {
    if (r <= 0) return 1;
    const e = Math.pow(10, Math.floor(Math.log10(r)));
    const f = r / e;
    return (f <= 1 ? 1 : f <= 2 ? 2 : f <= 5 ? 5 : 10) * e;
  }

  // Bei Kosten/Verbrauch zeigt partialCount nur eingerechnete Teiltankungen; gestrichelt wird nur bei Einzeltankungen.
  const isPartial = p => view !== 'cons' && view !== 'cost' && p.partialCount > 0;

  const g = $derived.by(() => {
    const pts = points;
    const n = pts.length;
    const ys = pts.map(p => p.value);
    let lo = Math.min(...ys);
    let hi = Math.max(...ys);
    if (avg != null) {
      lo = Math.min(lo, avg);
      hi = Math.max(hi, avg);
    }
    if (view !== 'mileage' && type === 'bar') lo = 0;
    if (view !== 'mileage') lo = Math.min(lo, 0) === lo && lo < 0 ? lo : Math.max(0, lo - (hi - lo) * 0.15);
    if (hi === lo) {
      hi += 1;
      lo = Math.max(0, lo - 1);
    }
    const step = niceStep((hi - lo) / 4);
    lo = Math.floor(lo / step) * step;
    hi = Math.ceil(hi / step) * step;
    const yS = v => T + ih - ((v - lo) / (hi - lo)) * ih;
    const t0 = Date.parse(pts[0].date);
    const t1 = Date.parse(pts[n - 1].date);
    const xS = (p, i) => (type === 'bar' || t1 === t0 ? L + ((i + 0.5) * iw) / n : L + ((Date.parse(p.date) - t0) / (t1 - t0)) * iw);
    const dec = step < 0.1 ? 3 : step < 1 ? 2 : step < 10 ? 1 : 0;
    const grid = [];
    for (let v = lo; v <= hi + step / 2; v += step) grid.push({ y: yS(v), label: num(v, dec) });
    const li = [0, Math.floor((n - 1) / 2), n - 1].filter((v, i, a) => a.indexOf(v) === i);
    const xl = li.map(i => ({
      x: xS(pts[i], i),
      anchor: i === 0 && n > 1 ? 'start' : i === n - 1 && n > 1 ? 'end' : 'middle',
      label: fdate(pts[i].date).slice(0, 6) + fdate(pts[i].date).slice(8),
    }));
    const xy = pts.map((p, i) => ({ p, x: xS(p, i), y: yS(p.value), partial: isPartial(p), tip: `${fdate(p.date)}: ${num(p.value, decimals)} ${unit}` }));
    const d = xy.map((q, i) => `${i ? 'L' : 'M'}${q.x.toFixed(1)},${q.y.toFixed(1)}`).join('');
    const area = n > 1 ? `${d}L${xy[n - 1].x},${T + ih}L${xy[0].x},${T + ih}Z` : '';
    let ref = null;
    if (avgLabel && n > 1) ref = { x1: xy[0].x, x2: xy[n - 1].x, y1: xy[0].y, y2: xy[n - 1].y };
    else if (avg != null) ref = { x1: L, x2: W - R, y1: yS(avg), y2: yS(avg) };
    return { n, grid, xl, xy, d, area, ref, bw: Math.min(36, (iw / n) * 0.65), base: T + ih };
  });
</script>

<div class="chart" bind:clientWidth={width}>
  <svg viewBox="0 0 {W} {H}" role="img" aria-label="Diagramm">
    {#each g.grid as t}
      <line x1={L} x2={W - R} y1={t.y} y2={t.y} stroke="var(--line)" stroke-width="1" />
      <text x={L - 6} y={t.y + 4} text-anchor="end">{t.label}</text>
    {/each}
    {#if g.ref}
      <line x1={g.ref.x1} x2={g.ref.x2} y1={g.ref.y1} y2={g.ref.y2} stroke="var(--brand-2)" stroke-width="1.5" stroke-dasharray="6 4" />
    {/if}
    {#if type === 'bar'}
      {#each g.xy as q (q.p.refuelingId)}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <rect
          x={q.x - g.bw / 2} y={q.y} width={g.bw} height={Math.max(1, g.base - q.y)} rx="3" fill={color}
          fill-opacity={q.partial ? 0.35 : 1}
          stroke={q.partial ? color : q.p.odd ? 'var(--bad)' : 'none'}
          stroke-width={q.p.odd ? 2.5 : 1}
          stroke-dasharray={q.partial ? '3 2' : undefined}
          style="cursor:pointer" onclick={() => onpick?.(q.p.refuelingId)}
        ><title>{q.tip}</title></rect>
      {/each}
    {:else}
      {#if g.n > 1}<path d={g.area} fill={color} opacity=".12" />{/if}
      <path d={g.d} fill="none" stroke={color} stroke-width="2.4" stroke-linejoin="round" />
      {#each g.xy as q, i (q.p.refuelingId)}
        <circle
          cx={q.x} cy={q.y} r={i === g.n - 1 ? 5 : 3.5}
          fill={i === g.n - 1 && !q.partial ? color : 'var(--surface)'} stroke={color} stroke-width="2"
          stroke-dasharray={q.partial ? '2 2' : undefined}
        />
        {#if q.p.odd}<circle cx={q.x} cy={q.y} r="8" fill="none" stroke="var(--bad)" stroke-width="2" />{/if}
        <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
        <circle cx={q.x} cy={q.y} r="12" fill="transparent" style="cursor:pointer" onclick={() => onpick?.(q.p.refuelingId)}><title>{q.tip}</title></circle>
      {/each}
    {/if}
    {#each g.xl as t}
      <text x={t.x} y={H - 8} text-anchor={t.anchor}>{t.label}</text>
    {/each}
  </svg>
</div>
