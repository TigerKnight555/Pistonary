// Reine Logik für offline: was zwischengespeichert wird und wie wartende
// Tankungen übertragen werden.

// Nur Dashboard und Tankbuch; nie Konto-, System- oder Geheimdaten.
const CACHEABLE = /^\/api\/(auth\/me|cars|maintenance\/types|cars\/\d+(\/(maintenance|todos|costs|refuelings|tires|shopping|catalog|fuel\/stats))?)(\?.*)?$/;

export const cacheable = url => CACHEABLE.test(url);

export function standText(at) {
  const d = new Date(at);
  const two = n => String(n).padStart(2, '0');
  return `Stand vom ${two(d.getDate())}.${two(d.getMonth() + 1)}.${d.getFullYear()}, ${two(d.getHours())}:${two(d.getMinutes())} Uhr`;
}

// Fehlt ein einzelnes Fahrzeug im Speicher, reicht der Eintrag aus der Liste.
export function carFromList(url, list) {
  const id = Number(url.match(/^\/api\/cars\/(\d+)$/)?.[1]);
  return (id && list?.find(c => c.id === id)) || null;
}

// Fehler, bei denen die Übertragung anhält und später erneut versucht.
const pause = status => status === 0 || status === 401 || status === 403 || status === 429 || status >= 500;

// Sendet der Reihe nach. Einträge mit Fehlermeldung warten auf eine Korrektur;
// verworfen wird nie etwas. Liefert die Zahl der übertragenen.
export async function flushQueue(entries, { send, sent, rejected }) {
  let count = 0;
  for (const entry of [...entries].sort((a, b) => a.at - b.at)) {
    if (entry.error) continue;
    try {
      await send(entry);
    } catch (e) {
      if (e.status == null || pause(e.status)) break;
      await rejected(entry, e.message);
      continue;
    }
    await sent(entry);
    count++;
  }
  return count;
}
