// Stapel der umkehrbaren Löschungen (rein): das Neueste zuerst.
export const UNDO_MS = 7000;

export const push = (stack, token) => [...stack, token].slice(-20);

export const label = n => (n > 1 ? `${n} Einträge gelöscht` : 'Gelöscht');
