<script>
  import { api } from '../../lib/api.js';
  import { quick } from '../../lib/quick.svelte.js';
  import { resource } from '../../lib/resource.svelte.js';
  import { shrinkImage } from '../../lib/image.js';
  import { MAX_PLATES, RECEIPT_SIZE, attachmentUrl, roomFor } from '../../lib/attachments.js';
  import Thumbs from '../../components/Thumbs.svelte';
  import { isMember } from '../../lib/share.js';

  let { car } = $props();
  const member = $derived(isMember(car));

  const plates = resource(() => `/api/cars/${car.id}/plates`);
  const items = $derived((plates.data ?? []).map(a => ({ key: a.id, url: attachmentUrl(a), label: 'Typenschild' })));
  let error = $state('');
  let progress = $state('');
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
      await plates.reload();
      busy = false;
      progress = '';
      quick.saved(); // auch nach Fehlern den gespeicherten Stand zeigen
    }
  }

  function add(e) {
    const files = [...e.currentTarget.files];
    e.currentTarget.value = '';
    const n = roomFor(items.length, files.length, MAX_PLATES);
    const carId = car.id;
    run(async () => {
      for (let i = 0; i < n; i++) {
        progress = `Bild ${i + 1} von ${n} wird hochgeladen …`;
        await api.uploadNew(`/api/cars/${carId}/plates`, await shrinkImage(files[i], RECEIPT_SIZE, RECEIPT_SIZE));
      }
      if (n < files.length) throw new Error(`Höchstens ${MAX_PLATES} Fotos, der Rest wurde nicht hochgeladen.`);
    });
  }

  function remove(id) {
    if (confirm('Dieses Foto löschen?')) run(() => api.del(`/api/attachments/${id}`));
  }
</script>

<section class="card">
  <header>
    <div>
      <h2>Foto vom Typenschild</h2>
      <div class="small muted">Bis zu {MAX_PLATES} Fotos, zum Vergrößern antippen.</div>
    </div>
  </header>
  {#if plates.error}<div class="errline">{plates.error}</div>{/if}
  {#if plates.data}
    <Thumbs {items} onremove={member ? null : remove} disabled={busy} />
    {#if !member}
      <label class="btn filebtn" class:disabled={busy || items.length >= MAX_PLATES} style="margin-top:10px">
        + Foto hinzufügen
        <input type="file" accept="image/*" multiple disabled={busy || items.length >= MAX_PLATES} onchange={add}>
      </label>
    {:else if !items.length}
      <p class="muted">Noch keine Fotos.</p>
    {/if}
  {:else if !plates.error}
    <p class="muted">Wird geladen …</p>
  {/if}
  {#if progress}<p class="small muted" role="status">{progress}</p>{/if}
  <div class="errline" role="alert">{error}</div>
</section>
