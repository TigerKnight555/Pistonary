// Meldung "Gelöscht · Rückgängig". Gelöscht ist bereits; wer den Tab schließt,
// verliert nichts.
import { api, onUndoable } from './api.js';
import { quick } from './quick.svelte.js';
import { UNDO_MS, push, undoTop } from './undo.js';

let stack = $state([]);
let message = $state('');
let timer;
let busy = false;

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
    if (!token || busy) return;
    busy = true;
    clearTimeout(timer);
    const result = await undoTop([token], t => api.post(`/api/undo/${t}`));
    busy = false;
    // Während des Wartens kann Neues dazugekommen sein.
    if (!result.stack.length) stack = stack.filter(t => t !== token);
    message = result.message;
    arm();
    quick.refresh();
  },
};
