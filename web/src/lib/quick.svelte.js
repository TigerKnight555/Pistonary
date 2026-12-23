// Schnellerfassung: Seiten und Karten fordern hier einen Dialog an (QuickHost
// zeigt ihn). version zählt Speichervorgänge; wer Daten lädt, hängt sich daran.
let request = $state(null); // { kind: 'menu'|'refuel'|'visit'|'todo'|'event'|'expense', carId, preTypeId?, todo? }
let version = $state(0);

export const quick = {
  get request() { return request; },
  get version() { return version; },
  open(r) { request = r; },
  close() { request = null; },
  // Daten neu laden, ohne einen offenen Dialog zu schließen.
  refresh() {
    version++;
  },
  saved() {
    request = null;
    version++;
  },
};
