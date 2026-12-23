// Meldung "Gelöscht · Rückgängig". Gelöscht ist bereits; wer den Tab schließt,
// verliert nichts.
import { api, onUndoable } from './api.js';
import { quick } from './quick.svelte.js';
import { UNDO_MS, push } from './undo.js';

let stack = $state([]);
let message = $state('');
let timer;

function arm() {
  clearTimeout(timer);
  timer = setTimeout(() => {
    stack = [];
    message = '';
  }, UNDO_MS);
}

onUndoable(token => {
  stack = push(stack, token);
  message = '';
  arm();
});

export const undo = {
  get count() { return stack.length; },
  get message() { return message; },
  clear() {
    clearTimeout(timer);
    stack = [];
    message = '';
  },
  async restore() {
    const token = stack.at(-1);
    if (!token) return;
    stack = stack.slice(0, -1);
    try {
      await api.post(`/api/undo/${token}`);
      message = 'Wiederhergestellt.';
    } catch (e) {
      message = e.message;
    }
    arm();
    quick.refresh();
  },
};
