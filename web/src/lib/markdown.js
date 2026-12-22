// Kleiner Leser für Release-Notizen: Überschriften, Listen, Absätze, Codeblöcke,
// dazu **fett** und `Code` im Text. Er liefert Daten, kein HTML; Markdown.svelte
// baut daraus Elemente. Alles Unbekannte bleibt Text.

export function parseInline(text) {
  const out = [];
  let last = 0;
  for (const m of text.matchAll(/`([^`]+)`|\*\*(?=\S)(.+?)\*\*/g)) {
    if (m.index > last) out.push({ type: 'text', text: text.slice(last, m.index) });
    out.push(m[1] !== undefined ? { type: 'code', text: m[1] } : { type: 'bold', text: m[2].replaceAll('`', '') });
    last = m.index + m[0].length;
  }
  if (last < text.length) out.push({ type: 'text', text: text.slice(last) });
  return out;
}

export function parseMarkdown(source) {
  const blocks = [];
  let open = null; // Absatz oder Liste, die die nächste Zeile fortsetzen kann
  let code = null;

  for (const line of String(source ?? '').split(/\r?\n/)) {
    if (/^\s*```/.test(line)) {
      if (code) code = null;
      else blocks.push((code = { type: 'code', lines: [] }));
      open = null;
      continue;
    }
    if (code) {
      code.lines.push(line);
      continue;
    }
    if (!line.trim()) {
      open = null;
      continue;
    }
    const heading = line.match(/^ {0,3}(#{1,6})\s+(.*?)\s*#*\s*$/);
    if (heading) {
      blocks.push({ type: 'heading', text: heading[2] });
      open = null;
      continue;
    }
    const item = line.match(/^\s*(?:[-*+]|(\d+)[.)])\s+(.*)$/);
    if (item) {
      const ordered = item[1] !== undefined;
      let list = open ?? blocks.at(-1);
      if (list?.type !== 'list' || list.ordered !== ordered) blocks.push((list = { type: 'list', ordered, items: [] }));
      list.items.push(item[2]);
      open = list;
      continue;
    }
    if (open?.type === 'list') open.items[open.items.length - 1] += ` ${line.trim()}`;
    else if (open) open.text += ` ${line.trim()}`;
    else blocks.push((open = { type: 'paragraph', text: line.trim() }));
  }

  return blocks.map(b => {
    if (b.type === 'code') return { type: 'code', text: b.lines.join('\n') };
    if (b.type === 'list') return { ...b, items: b.items.map(parseInline) };
    return { type: b.type, parts: parseInline(b.text) };
  });
}
