import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parseInline, parseMarkdown } from './markdown.js';

const text = t => ({ type: 'text', text: t });

test('parseInline', () => {
  assert.deepEqual(parseInline('Neu: **Sicherung** mit `restore`.'), [
    text('Neu: '), { type: 'bold', text: 'Sicherung' }, text(' mit '), { type: 'code', text: 'restore' }, text('.'),
  ]);
  assert.deepEqual(parseInline('`**roh**`'), [{ type: 'code', text: '**roh**' }]);
  assert.deepEqual(parseInline('2 ** 3 und offen **x'), [text('2 ** 3 und offen **x')]);
  assert.deepEqual(parseInline(''), []);
});

test('parseMarkdown: Blöcke', () => {
  const src = '## Neu\r\n\r\nErste Zeile\r\nzweite\r\n\r\n- a\r\n  weiter\r\n- **b**\r\n\r\n1. eins\r\n2. zwei\r\n\r\n```bash\r\n# kein Titel\r\n- keine Liste\r\n```\r\nEnde';
  assert.deepEqual(parseMarkdown(src), [
    { type: 'heading', parts: [text('Neu')] },
    { type: 'paragraph', parts: [text('Erste Zeile zweite')] },
    { type: 'list', ordered: false, items: [[text('a weiter')], [{ type: 'bold', text: 'b' }]] },
    { type: 'list', ordered: true, items: [[text('eins')], [text('zwei')]] },
    { type: 'code', text: '# kein Titel\n- keine Liste' },
    { type: 'paragraph', parts: [text('Ende')] },
  ]);
});

test('parseMarkdown: HTML bleibt Text, Unfertiges bricht nicht', () => {
  assert.deepEqual(parseMarkdown('<img src=x onerror=alert(1)>'), [
    { type: 'paragraph', parts: [text('<img src=x onerror=alert(1)>')] },
  ]);
  assert.deepEqual(parseMarkdown('```\noffen'), [{ type: 'code', text: 'offen' }]);
  assert.deepEqual(parseMarkdown(''), []);
  assert.deepEqual(parseMarkdown(null), []);
  assert.equal(parseMarkdown('#keine Überschrift')[0].type, 'paragraph');
});
