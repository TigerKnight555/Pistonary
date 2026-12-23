// Belege, Fotos und Typenschild-Bilder (ohne DOM).
export const MAX_VISIT_IMAGES = 10;
export const MAX_PLATES = 5;
export const RECEIPT_SIZE = 2000; // größer als beim Fahrzeugbild, damit Belege lesbar bleiben
export const KIND_LABELS = { invoice: 'Beleg', photo: 'Foto', plate: 'Typenschild' };

export const attachmentUrl = a => `/api/attachments/${a.id}?v=${a.version}`;

// Wie viele von count neuen Bildern noch Platz haben.
export const roomFor = (used, count, max) => Math.max(0, Math.min(count, max - used));

async function remove(api, id) {
  try {
    await api.del(`/api/attachments/${id}`);
  } catch (e) {
    if (e.status !== 404) throw e; // schon weg
  }
}

// Speichert den Termin und danach seine Bilder. state merkt sich, was schon
// erledigt ist (savedId, removed, pending): ein neuer Versuch legt den Termin
// nicht noch einmal an und lädt nichts doppelt hoch.
export async function saveVisitWithImages(api, state, { carId, input, todoId = null, onprogress = () => {}, onuploaded = () => {} }) {
  if (state.savedId == null) {
    const created = await api.post(`/api/cars/${carId}/visits`, todoId == null ? input : { ...input, todoId });
    state.savedId = created.id;
  } else {
    await api.put(`/api/visits/${state.savedId}`, input);
  }
  try {
    while (state.removed.length) {
      await remove(api, state.removed[0]);
      state.removed.shift();
    }
    const total = state.pending.length;
    for (let done = 0; state.pending.length; done++) {
      onprogress(`Bild ${done + 1} von ${total} wird hochgeladen …`);
      const p = state.pending[0];
      const saved = await api.uploadNew(`/api/visits/${state.savedId}/attachments?kind=${p.kind}`, p.blob);
      state.pending.shift();
      onuploaded(p, saved);
    }
  } catch (e) {
    throw new Error(`Der Termin ist gespeichert, aber nicht alle Bilder: ${e.message} „Speichern“ versucht es noch einmal.`);
  } finally {
    onprogress('');
  }
}
