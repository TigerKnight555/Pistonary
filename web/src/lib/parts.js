// Teilekatalog und Einkaufsliste (ohne DOM).
import { addDays } from './dashboard.js';

// Wie im Server (maint/shopping.go): Nummern ohne Trennzeichen vergleichen; haben
// beide eine, entscheidet sie, sonst die Bezeichnung.
export const normNo = s => String(s ?? '').toLowerCase().replace(/[^a-z0-9]/g, '');
const lower = s => String(s ?? '').trim().toLowerCase();

export function samePart(a, b) {
  const [x, y] = [normNo(a.partNo), normNo(b.partNo)];
  if (x && y) return x === y;
  return lower(a.name) !== '' && lower(a.name) === lower(b.name);
}

export const catalogNumbers = e => [e.oemNo, ...e.numbers.map(n => n.number)].filter(Boolean);
export const mainNumber = e => catalogNumbers(e)[0] ?? '';

// Gehört das verbaute Teil zum Katalogeintrag (Name oder eine seiner Nummern)?
export function inCatalog(entry, part) {
  const no = normNo(part.partNo);
  return (no !== '' && catalogNumbers(entry).some(n => normNo(n) === no)) || lower(entry.name) === lower(part.name);
}

// Verbaute Teile aller Termine (visits: neueste zuerst), je Nummer bzw. Name einmal.
export function usedParts(visits) {
  const by = new Map();
  for (const v of visits) {
    for (const p of v.parts) {
      if (!p.name) continue;
      const key = normNo(p.partNo) || lower(p.name);
      let u = by.get(key);
      if (!u) {
        u = { key, name: p.name, partNo: p.partNo, date: v.date, priceCents: null, count: 0, typeIds: [] };
        by.set(key, u);
      }
      u.count++;
      u.priceCents ??= p.priceCents;
      for (const i of v.items) if (!u.typeIds.includes(i.typeId)) u.typeIds.push(i.typeId);
    }
  }
  return [...by.values()];
}

// Suche über Bezeichnungen und Nummern; Nummern auch ohne Trennzeichen.
export function matches(query, texts) {
  const q = lower(query);
  if (!q) return true;
  const n = normNo(q);
  return texts.some(t => t && (lower(t).includes(q) || (n !== '' && normNo(t).includes(n))));
}

export const catalogTexts = e => [e.name, e.oemNo, e.notes, ...e.numbers.flatMap(n => [n.brand, n.number])];

// Nummer zur eingegebenen Bezeichnung: erst aus dem Katalog, sonst die zuletzt verbaute.
export function numberFor(name, catalog, used) {
  const n = lower(name);
  if (!n) return '';
  const entry = catalog.find(e => lower(e.name) === n && mainNumber(e));
  if (entry) return mainNumber(entry);
  return used.find(u => lower(u.name) === n && u.partNo)?.partNo ?? '';
}

// Teile des jüngsten Termins mit dieser Art; bevorzugt Termine nur mit dieser
// Arbeit, deren Teile sicher dazugehören.
function lastPartsFor(visits, typeId) {
  const with_ = visits.filter(v => v.parts.some(p => p.name) && v.items.some(i => i.typeId === typeId));
  return (with_.find(v => v.items.length === 1) ?? with_[0])?.parts.filter(p => p.name) ?? [];
}

// Vorschläge für alles, was fällig oder bald fällig ist oder (in 60 Tagen)
// vorgemerkt: aus dem Katalog und vom letzten Mal, ohne schon Gelistetes.
export function shopSuggestions({ entries, visits, catalog, items, todos = [], today }) {
  const wanted = new Map();
  for (const e of entries) {
    const due = e.status === 'overdue' || e.status === 'soon';
    if (e.tracked && e.interval?.active !== false && due) wanted.set(e.type.id, e.type.label);
  }
  for (const t of todos) {
    if (t.typeId == null || wanted.has(t.typeId) || (t.until && t.until > addDays(today, 60))) continue;
    const e = entries.find(x => x.type.id === t.typeId);
    if (e) wanted.set(t.typeId, e.type.label);
  }
  const taken = items.filter(i => !i.done);
  const out = [];
  for (const [typeId, label] of wanted) {
    const own = catalog.filter(e => e.typeId === typeId);
    const candidates = [
      ...own.map(e => ({ name: e.name, partNo: mainNumber(e) })),
      // Vom letzten Mal nur, was nicht schon der Katalog abdeckt.
      ...lastPartsFor(visits, typeId).filter(p => !own.some(e => inCatalog(e, p))).map(p => ({ name: p.name, partNo: p.partNo })),
    ];
    const add = [];
    for (const c of candidates) {
      if (taken.some(t => samePart(t, c))) continue;
      const item = { name: c.name, partNo: c.partNo, done: false, typeId };
      taken.push(item);
      add.push(item);
    }
    if (add.length) out.push({ typeId, label, items: add });
  }
  return out;
}

export function catalogForm(entry, preset = {}) {
  const e = entry ?? preset;
  return {
    name: e.name ?? '', typeId: e.typeId ?? '', oemNo: e.oemNo ?? '', notes: e.notes ?? '',
    numbers: (e.numbers ?? []).map(n => ({ brand: n.brand, number: n.number })),
  };
}

export const catalogInput = f => ({
  name: f.name.trim(), typeId: f.typeId === '' ? null : Number(f.typeId), oemNo: f.oemNo.trim(), notes: f.notes.trim(),
  numbers: f.numbers.map(n => ({ brand: n.brand.trim(), number: n.number.trim() })).filter(n => n.brand || n.number),
});
