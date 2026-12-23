<script>
  import { session } from '../../lib/session.svelte.js';
  import { autoColor } from '../../lib/autocolor.svelte.js';
  import { PRESETS, DEFAULT_COLORS } from '../../lib/theme.js';

  let { save } = $props();

  const s = $derived(session.settings);
  const colors = $derived(s.colors ?? DEFAULT_COLORS);
  const info = $derived(autoColor.info);
  const FIELDS = [['primary', 'Hauptfarbe'], ['secondary', 'Zweitfarbe'], ['accent', 'Akzent']];

  const preset = ([, primary, secondary, accent]) => save({ colors: { primary, secondary, accent }, autoColor: false });
</script>

<section class="card">
  <header><h2>Farben</h2><button type="button" class="btn small" onclick={() => save({ colors: null, autoColor: false })}>Standardfarben</button></header>
  <label class="check" style="margin-bottom:6px">
    <input type="checkbox" checked={s.autoColor} onchange={e => save({ autoColor: e.currentTarget.checked })}>Farben automatisch aus dem Fahrzeugfoto
  </label>
  <p class="small muted" style="margin:0 0 12px 26px">
    {#if !s.autoColor}
      Übernimmt die Lackfarbe des ausgewählten Autos und wechselt beim Fahrzeugwechsel mit.
    {:else if !info}
      Wird ermittelt …
    {:else if !info.car}
      Noch kein Fahrzeug.
    {:else if !info.hasImage}
      {info.car} hat noch kein Foto. Bis dahin gelten die Standardfarben.
    {:else if info.colors}
      Aus dem Foto von {info.car}:
      {#each Object.values(info.colors) as c}<i class="swatch" style="background:{c}"></i>{/each}
      Wechselt mit dem ausgewählten Auto.
    {:else}
      Im Foto von {info.car} wurde keine markante Farbe gefunden (z. B. silbernes Auto). Es gelten die Standardfarben.
    {/if}
  </p>
  <div class="presets" style={s.autoColor ? 'opacity:.5' : ''}>
    {#each PRESETS as p (p[0])}
      <button type="button" class="preset" onclick={() => preset(p)}>
        <span class="s"><i style="background:{p[1]}"></i><i style="background:{p[2]}"></i><i style="background:{p[3]}"></i></span>{p[0]}
      </button>
    {/each}
  </div>
  <div class="fgrid" style="margin-top:14px">
    {#each FIELDS as [k, l]}
      <label class="f">
        <span>{l}</span>
        <input type="color" value={colors[k]} style="height:42px;padding:3px;width:100%"
          onchange={e => save({ colors: { ...colors, [k]: e.currentTarget.value }, autoColor: false })}>
      </label>
    {/each}
  </div>
</section>

<style>
  .swatch { width: 18px; height: 18px; border-radius: 4px; display: inline-block; vertical-align: middle; margin-right: 4px; }
</style>
