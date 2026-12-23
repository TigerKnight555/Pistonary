<script>
  import { untrack } from 'svelte';

  let { settings, onsave } = $props();

  let f = $state(untrack(() => ({ enabled: settings.enabled, time: settings.time, keep: settings.keep })));

  function save(e) {
    e.preventDefault();
    onsave({ enabled: f.enabled, time: f.time, keep: Number(f.keep) });
  }
</script>

<form onsubmit={save}>
  <h3>Automatisch</h3>
  <label class="check"><input type="checkbox" bind:checked={f.enabled}>Täglich sichern</label>
  <div class="fgrid">
    <label class="f"><span>Uhrzeit</span><input type="time" required bind:value={f.time}></label>
    <label class="f"><span>Sicherungen aufbewahren</span><input type="number" min="1" max="365" required bind:value={f.keep}></label>
  </div>
  <button type="submit" class="btn">Einstellungen speichern</button>
</form>

<style>
  form { display: flex; flex-direction: column; align-items: flex-start; gap: 10px; margin: 20px 0; }
  .fgrid { width: 100%; max-width: 480px; }
</style>
