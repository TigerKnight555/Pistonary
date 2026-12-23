// Lädt eine URL und erneut nach jedem Speichern (quick.version). Bei neuer URL
// (z. B. Fahrzeugwechsel) wird der alte Stand verworfen, überholte Antworten
// ebenfalls. Nur beim Aufbau einer Komponente aufrufen.
import { api } from './api.js';
import { quick } from './quick.svelte.js';

export function resource(url) {
  let data = $state(null);
  let error = $state('');
  let seq = 0;
  let shown = null;

  function load(u) {
    const s = ++seq;
    return api.get(u).then(
      d => {
        if (s !== seq) return;
        data = d;
        error = '';
      },
      e => {
        if (s === seq) error = e.message;
      },
    );
  }

  $effect.pre(() => {
    const u = url();
    void quick.version;
    if (u !== shown) {
      shown = u;
      data = null;
      error = '';
    }
    if (u == null) seq++;
    else load(u);
  });

  return {
    get data() { return data; },
    get error() { return error; },
    // Neu laden und abwarten, z. B. um Knöpfe so lange zu sperren.
    reload: () => (shown == null ? Promise.resolve() : load(shown)),
  };
}
