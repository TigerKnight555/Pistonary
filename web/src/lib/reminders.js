// Formularlogik der Erinnerungen per Discord oder E-Mail (rein).
export const reminderForm = s => ({
  // Neu: E-Mail, sofern eingerichtet, sonst Discord.
  channel: !s.configured && s.mailReady ? 'email' : s.channel, webhookUrl: '', maint: s.maint, todos: s.todos, tires: s.tires, backup: s.backup, resetCode: s.resetCode, password: '', time: s.time,
});

// Codes an einen neuen Kanal nur mit Passwort (prüft auch der Server).
export const needsPassword = (f, s) => f.channel !== 'email' && f.resetCode && (!s.resetCode || !!f.webhookUrl.trim());

export function validateReminder(f, state) {
  if (f.channel !== 'email' && !f.webhookUrl.trim() && !(state.configured && state.channel !== 'email')) return 'Bitte die Webhook-Adresse eintragen.';
  if (!/^\d\d:\d\d$/.test(f.time)) return 'Bitte eine Uhrzeit angeben.';
  if (needsPassword(f, state) && !f.password) return 'Bitte zur Bestätigung dein aktuelles Passwort eingeben.';
  return '';
}

export const feedUrl = (origin, token) => `${origin}/kalender/${token}.ics`;
