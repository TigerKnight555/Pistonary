<script>
  import { api } from '../../lib/api.js';
  import { go } from '../../lib/router.svelte.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { resource } from '../../lib/resource.svelte.js';
  import { session } from '../../lib/session.svelte.js';
  import { isMember, leaveText, removeShareText } from '../../lib/share.js';

  // Je Fahrzeug neu aufbauen ({#key car.id}).
  let { car } = $props();

  const member = $derived(isMember(car));
  const shares = resource(() => (member ? null : `/api/cars/${car.id}/shares`));
  let email = $state('');
  let error = $state('');
  let busy = $state(false);

  async function run(work) {
    if (busy) return;
    busy = true;
    error = '';
    try {
      await work();
    } catch (e) {
      error = e.message;
    } finally {
      busy = false;
    }
  }

  function add(e) {
    e.preventDefault();
    run(async () => {
      await api.post(`/api/cars/${car.id}/shares`, { email });
      email = '';
      quick.saved(); // Liste und „geteilt mit“ neu laden
    });
  }

  function remove(s) {
    if (!confirm(removeShareText(s.name))) return;
    run(async () => {
      await api.del(`/api/cars/${car.id}/shares/${s.userId}`);
      quick.saved();
    });
  }

  function leave() {
    if (!confirm(leaveText(car))) return;
    run(async () => {
      await api.del(`/api/cars/${car.id}/shares/${session.user.id}`);
      go('/garage', { force: true });
    });
  }
</script>

{#if member}
  <section class="card">
    <h2>Geteiltes Fahrzeug</h2>
    <p>
      {car.ownerName} hat dieses Fahrzeug mit dir geteilt. Du siehst alles und kannst Tankungen, Wartungen, Kosten und
      andere Einträge erfassen, ändern und löschen. Stammdaten, Bild, FIN-Daten, Teilen und Löschen des Fahrzeugs bleiben
      dem Besitzer.
    </p>
    <button type="button" class="btn danger" onclick={leave} disabled={busy}>Fahrzeug nicht mehr anzeigen</button>
    <div class="errline" role="alert">{error}</div>
  </section>
{:else}
  <section class="card">
    <header>
      <div>
        <h2>Mit anderen teilen</h2>
        <div class="small muted">
          Zum Beispiel für ein Familienauto. Mitbenutzer sehen alles zu diesem Fahrzeug und können Einträge erfassen,
          ändern und löschen.
        </div>
      </div>
    </header>
    {#if shares.error}<div class="errline">{shares.error}</div>{/if}
    {#if !shares.data}
      {#if !shares.error}<p class="muted">Wird geladen …</p>{/if}
    {:else if !shares.data.length}
      <p class="muted">Noch mit niemandem geteilt.</p>
    {:else}
      <ul class="list">
        {#each shares.data as s (s.userId)}
          <li>
            <div class="who"><strong>{s.name}</strong><div class="small muted">{s.email}</div></div>
            <button type="button" class="btn small danger" onclick={() => remove(s)} disabled={busy} aria-label="{s.name} entfernen">Entfernen</button>
          </li>
        {/each}
      </ul>
    {/if}
    <form class="add" novalidate onsubmit={add}>
      <label class="f"><span>E-Mail eines registrierten Benutzers</span><input type="email" autocomplete="off" bind:value={email}></label>
      <button type="submit" class="btn primary" disabled={busy || !email.trim()}>Teilen</button>
    </form>
    <div class="errline" role="alert">{error}</div>
  </section>
{/if}

<style>
  .list { list-style: none; margin: 0; padding: 0; }
  li { display: flex; flex-wrap: wrap; gap: 8px; justify-content: space-between; align-items: center; padding: 8px 0; border-bottom: 1px solid var(--line); }
  .who { min-width: 0; overflow-wrap: anywhere; }
  .add { display: flex; flex-wrap: wrap; gap: 10px; align-items: flex-end; margin-top: 12px; }
  .add label { flex: 1; min-width: 220px; }
</style>
