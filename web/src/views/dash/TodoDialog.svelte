<script>
  import { untrack } from 'svelte';
  import { api } from '../../lib/api.js';
  import { todoToForm, toTodoInput } from '../../lib/dashboard.js';
  import { legacyType } from '../../lib/maint.js';
  import Dialog from '../../components/Dialog.svelte';

  // todo = bestehende Vormerkung oder null (neu). types = alle Wartungsarten.
  let { car, todo, types, onsaved, onclose } = $props();

  let f = $state(untrack(() => todoToForm(todo)));
  let error = $state('');
  let busy = $state(false);
  let open = $state(true);

  async function run(request) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await request();
      open = false;
      onsaved();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  function save() {
    const input = toTodoInput(f);
    if (!input.title) {
      error = 'Bitte beschreiben, was ansteht.';
      return;
    }
    run(() => (todo ? api.put(`/api/todos/${todo.id}`, input) : api.post(`/api/cars/${car.id}/todos`, input)));
  }

  function remove() {
    run(() => api.del(`/api/todos/${todo.id}`));
  }
</script>

<Dialog {open} title={todo ? 'Vorgemerkte Arbeit' : 'Arbeit vormerken'} onsubmit={save} {onclose}>
  <p class="small muted" style="margin:0">{car.manufacturer} {car.model}. Für Dinge, die anstehen, aber noch nicht gemacht sind.</p>
  <label class="f"><span class="req">Was steht an?</span><input type="text" maxlength="200" placeholder="z. B. Bremsen vorn prüfen" bind:value={f.title}></label>
  <label class="f"><span>Spätestens bis (optional)</span><input type="date" bind:value={f.until}></label>
  <details class="sec" open={untrack(() => !!f.typeId || !!f.notes)}>
    <summary>Wartungsart, Notiz</summary>
    <div class="stack">
      <label class="f">
        <span>Wartungsart (optional)</span>
        <select bind:value={f.typeId}>
          <option value="">Keine Zuordnung</option>
          {#each types.filter(t => !legacyType(t) || t.id === todo?.typeId) as t (t.id)}<option value={t.id}>{t.label}</option>{/each}
        </select>
      </label>
      <label class="f"><span>Notiz</span><textarea maxlength="2000" bind:value={f.notes}></textarea></label>
    </div>
  </details>
  <div class="errline" role="alert">{error}</div>
  {#snippet actions()}
    {#if todo}<button type="button" class="btn danger left" onclick={remove} disabled={busy}>Löschen</button>{/if}
    <button type="button" class="btn" onclick={() => (open = false)}>Abbrechen</button>
    <button type="submit" class="btn primary" disabled={busy}>Speichern</button>
  {/snippet}
</Dialog>
