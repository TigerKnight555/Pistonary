// Stapel der umkehrbaren Löschungen (rein): das Neueste zuerst.
export const UNDO_MS = 7000;

export const push = (stack, token) => [...stack, token].slice(-20);

export const label = n => (n > 1 ? `${n} Einträge gelöscht` : 'Gelöscht');

// Nimmt den obersten Schlüssel erst weg, wenn er erledigt ist: ist der Server
// nicht erreichbar oder gestört, bleibt er für den nächsten Versuch.
export async function undoTop(stack, post) {
  const token = stack.at(-1);
  const rest = stack.slice(0, -1);
  try {
    await post(token);
  } catch (e) {
    if (e.status === 0 || e.status >= 500) return { stack, message: `${e.message} Bitte erneut versuchen.` };
    return { stack: rest, message: e.message };
  }
  return { stack: rest, message: 'Wiederhergestellt.' };
}
