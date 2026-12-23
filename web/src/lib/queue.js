// Führt Speicheraufträge nacheinander aus, damit keiner verloren geht. onidle
// läuft, sobald alle erledigt sind (auch nach Fehlern).
export function serialQueue(onidle) {
  let tail = Promise.resolve();
  let pending = 0;
  return {
    get busy() { return pending > 0; },
    run(task) {
      pending++;
      const result = tail.then(task);
      tail = result.catch(() => {}).then(() => {
        if (--pending === 0) onidle?.();
      });
      // Erst melden, wenn auch onidle durch ist.
      return tail.then(() => result);
    },
  };
}
