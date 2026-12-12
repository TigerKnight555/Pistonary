// CSV-Import für Tankungen: läuft komplett im Browser, das Backend bekommt fertige Datensätze.
import { MI } from './format.js';

const pad = n => String(n).padStart(2, '0');

// Zerlegt CSV-Text in Zeilen und Zellen (Trenner ; Tab oder , nach der Kopfzeile, Anführungszeichen, BOM).
export function parseCsv(text) {
  text = String(text).replace(/^﻿/, '');
  const first = text.split(/\r?\n/)[0] || '';
  const cnt = ch => first.split(ch).length - 1;
  const sep = [';', '\t', ','].sort((a, b) => cnt(b) - cnt(a))[0];
  const rows = [];
  let row = [];
  let cell = '';
  let inQ = false;
  for (let i = 0; i < text.length; i++) {
    const ch = text[i];
    if (inQ) {
      if (ch === '"') {
        if (text[i + 1] === '"') {
          cell += '"';
          i++;
        } else inQ = false;
      } else cell += ch;
    } else if (ch === '"') inQ = true;
    else if (ch === sep) {
      row.push(cell);
      cell = '';
    } else if (ch === '\n' || ch === '\r') {
      if (ch === '\r' && text[i + 1] === '\n') i++;
      row.push(cell);
      rows.push(row);
      row = [];
      cell = '';
    } else cell += ch;
  }
  if (cell || row.length) {
    row.push(cell);
    rows.push(row);
  }
  return rows.filter(r => r.some(x => x.trim()));
}

// "10.01.2026", "10.1.26" oder "2026-01-10" -> "2026-01-10"; sonst null (auch bei unmöglichem Datum).
export function deDate(s) {
  s = String(s ?? '').trim();
  let y, mo, d;
  let m = s.match(/^(\d{1,2})\.(\d{1,2})\.(\d{2,4})(?!\d)/);
  if (m) {
    d = +m[1];
    mo = +m[2];
    y = m[3].length === 2 ? 2000 + +m[3] : +m[3];
  } else {
    m = s.match(/^(\d{4})-(\d{2})-(\d{2})(?!\d)/);
    if (!m) return null;
    y = +m[1];
    mo = +m[2];
    d = +m[3];
  }
  const dt = new Date(Date.UTC(y, mo - 1, d));
  if (dt.getUTCFullYear() !== y || dt.getUTCMonth() !== mo - 1 || dt.getUTCDate() !== d) return null;
  return `${y}-${pad(mo)}-${pad(d)}`;
}

// comma=true: deutsches Format (Punkt = Tausender). Sonst ist der Punkt ein Dezimalpunkt,
// außer beim km-Stand ("105.000").
export function parseNum(s, comma, km = false) {
  s = String(s ?? '').trim().replace(/[€\s]/g, '');
  if (!s) return null;
  if (comma) s = s.replace(/\./g, '').replace(',', '.');
  else if (km && /^\d{1,3}(\.\d{3})+$/.test(s)) s = s.replace(/\./g, '');
  if (!/^-?(\d+\.?\d*|\.\d+)$/.test(s)) return null;
  return parseFloat(s);
}

const YES = ['ja', 'yes', '1', 'true', 'x'];

// Liest eine Tankungs-CSV. odoUnit: Einheit der Kilometerangaben ('km' oder 'mi').
// Ergebnis: { error } bei nicht erkennbaren Spalten, sonst { items, errors, total }.
export function parseRefuelings(text, odoUnit = 'km') {
  const rows = parseCsv(text);
  if (rows.length < 2) return { error: 'Die Datei enthält keine Daten.' };
  const h = rows[0].map(x => x.toLowerCase().trim());
  const col = (re, not) => h.findIndex(x => re.test(x) && !(not && not.test(x)));
  const PPL = /pro liter|€\/l|eur\/l|\/l\b|literpreis|per l/;
  const ci = {
    date: col(/datum|date/),
    km: col(/kilometer|\bkm\b|odometer|tacho/, /\/km|pro km/),
    l: col(/liter|menge|amount|quantity/, PPL),
    p: col(/gesamt|betrag|kosten|price|preis/, PPL),
    ppl: col(PPL),
    full: col(/voll|full|teil|partial/),
    st: col(/tankstelle|station/),
    grade: col(/sorte|kraftstoff|fuel/),
    notes: col(/notiz|bemerk|note/),
    miss: col(/lücke|missed|vergessen/),
  };
  if (ci.date < 0 || ci.km < 0 || ci.l < 0 || (ci.p < 0 && ci.ppl < 0)) {
    return {
      error: 'Die Spalten konnten nicht erkannt werden. Gebraucht werden mindestens Datum, Kilometerstand, Liter und Gesamtpreis (oder Preis pro Liter).',
      columns: rows[0],
    };
  }
  const cell = (r, i) => (i >= 0 ? String(r[i] ?? '').trim() : '');
  const body = rows.slice(1);
  const comma = body.some(r => [ci.l, ci.p, ci.ppl].some(i => /\d,\d/.test(cell(r, i))));
  const items = [];
  const errors = [];
  body.forEach((r, idx) => {
    const n = idx + 1;
    const date = deDate(cell(r, ci.date));
    const km = parseNum(cell(r, ci.km), comma, true);
    const liters = parseNum(cell(r, ci.l), comma);
    let price = ci.p >= 0 ? parseNum(cell(r, ci.p), comma) : null;
    if (price == null && ci.ppl >= 0 && liters) {
      const ppl = parseNum(cell(r, ci.ppl), comma);
      if (ppl != null) price = ppl * liters;
    }
    let problem = '';
    if (!date) problem = 'Das Datum ist ungültig.';
    else if (km == null || km < 0) problem = 'Der Kilometerstand fehlt oder ist ungültig.';
    else if (liters == null || liters <= 0) problem = 'Die Literzahl fehlt oder ist ungültig.';
    else if (price == null || price < 0) problem = 'Der Preis fehlt oder ist ungültig.';
    if (problem) {
      errors.push(`Zeile ${n}: ${problem}`);
      return;
    }
    // Leere Voll/Teil-Zelle = unbekannt: als Volltankung werten, damit der Verbrauch nicht verfälscht wird.
    const fv = cell(r, ci.full).toLowerCase();
    const partialCol = ci.full >= 0 && /teil|partial/.test(h[ci.full]);
    const yes = [...YES, 'voll'].includes(fv);
    const partial = ci.full < 0 || !fv ? false : partialCol ? yes : !yes;
    items.push({
      date,
      liters,
      priceCents: Math.round(price * 100),
      mileageKm: odoUnit === 'mi' ? Math.round(km * MI * 10) / 10 : km,
      partial,
      missed: YES.includes(cell(r, ci.miss).toLowerCase()),
      grade: cell(r, ci.grade),
      station: cell(r, ci.st),
      notes: cell(r, ci.notes),
    });
  });
  return { items, errors, total: body.length };
}
