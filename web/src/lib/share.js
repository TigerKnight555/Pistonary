// Geteilte Fahrzeuge (ohne DOM). Die Rechte prüft der Server; hier geht es nur
// darum, was die Oberfläche zeigt.
export const isMember = car => car?.role === 'member';

export const people = n => `${n} ${n === 1 ? 'Person' : 'Personen'}`;

// Kennzeichnung in Garage und Dashboard; leer bei nicht geteilten Fahrzeugen.
export function shareLabel(car) {
  if (isMember(car)) return `geteilt von ${car.ownerName}`;
  return car?.sharedCount ? `geteilt mit ${car.sharedCount}` : '';
}

export function deleteCarText(car) {
  const name = `${car.manufacturer} ${car.model}`;
  const shared = car.sharedCount
    ? ` Es ist mit ${people(car.sharedCount)} geteilt und wird auch dort gelöscht.`
    : '';
  return `${name} wird endgültig gelöscht.${shared} Zur Bestätigung LÖSCHEN eingeben.`;
}

export const removeShareText = name => `${name} nicht mehr mitbenutzen lassen? Die erfassten Einträge bleiben erhalten.`;

export const leaveText = car =>
  `${car.manufacturer} ${car.model} nicht mehr anzeigen? Deine Einträge bleiben beim Fahrzeug. Nur ${car.ownerName} kann es wieder mit dir teilen.`;

// Zusatz für die Rückfrage vor dem Löschen eines Kontos.
export const accountShareText = n => (n ? ` Deine Fahrzeuge sind mit ${people(n)} geteilt und werden auch dort gelöscht.` : '');
export const userShareText = (name, n) => (n ? ` Die Fahrzeuge von ${name} sind mit ${people(n)} geteilt und werden auch dort gelöscht.` : '');
