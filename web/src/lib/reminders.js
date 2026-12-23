// Formularlogik der Discord-Erinnerungen (rein).
export const reminderForm = s => ({ webhookUrl: '', maint: s.maint, todos: s.todos, tires: s.tires, backup: s.backup, time: s.time });

export function validateReminder(f, configured) {
  if (!f.webhookUrl.trim() && !configured) return 'Bitte die Webhook-Adresse eintragen.';
  if (!/^\d\d:\d\d$/.test(f.time)) return 'Bitte eine Uhrzeit angeben.';
  return '';
}

export const feedUrl = (origin, token) => `${origin}/kalender/${token}.ics`;
