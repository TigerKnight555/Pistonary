// Reine Logik der Wartungsseite. API: km und Cent; Formulare: Tacho-Einheit und Euro.
import { MI, num, fdate, parseDecimal, toCents, kmToOdo, odoToKm } from './format.js';

export const STATUS_TXT = { ok: 'OK', soon: 'Bald fällig', overdue: 'Überfällig', none: 'Nicht erfasst' };
export const UNREC = { purchase: 'Ab Kauf rechnen', due: 'Sofort fällig', none: 'Nicht bewerten' };
export const SEASONS = { summer: 'Sommerreifen', winter: 'Winterreifen', allseason: 'Ganzjahresreifen' };
export const OILS = ['0W-16', '0W-20', '0W-30', '0W-40', '5W-20', '5W-30', '5W-40', '10W-40', '10W-60', '15W-40', '20W-50'];

export const dist = (km, unit) => `${num(unit === 'mi' ? km / MI : km, 0)} ${unit === 'mi' ? 'mi' : 'km'}`;

export function span(days) {
  if (days >= 360) { // 360 bis 364 Tage (auch als Rest) gelten als volles Jahr
    const rest = days % 365;
    const y = Math.floor(days / 365) + (rest >= 360 ? 1 : 0);
    const m = rest >= 360 ? 0 : Math.floor(rest / 30);
    return `${y}${y === 1 ? ' Jahr' : ' Jahren'}${m ? ` ${m} Mon.` : ''}`;
  }
  if (days >= 30) {
    const m = Math.floor(days / 30);
    return `${m}${m === 1 ? ' Monat' : ' Monaten'}`;
  }
  return `${days}${days === 1 ? ' Tag' : ' Tagen'}`;
}

// entry: Eintrag aus overview.types
export function remainText(entry, unit) {
  if (entry.status === 'none' && !entry.count) return 'Noch nicht erfasst';
  const parts = [];
  const d = entry.remainingDays;
  if (d != null) parts.push(d < 0 ? `seit ${span(-d)} überfällig` : d === 0 ? 'heute fällig' : `in ${span(d)}`);
  const k = entry.remainingKm;
  if (k != null) parts.push(k <= 0 ? `${dist(-k, unit)} drüber` : `noch ${dist(k, unit)}`);
  return parts.length ? parts.join(' oder ') : entry.note || 'Kein Intervall hinterlegt';
}

export const statusText = entry => (entry.status === 'none' && entry.count ? 'Ohne Fälligkeit' : STATUS_TXT[entry.status]);

export function intervalText(km, months, unit) {
  const p = [];
  if (months) p.push(months % 12 === 0 ? `${months / 12} ${months === 12 ? 'Jahr' : 'Jahre'}` : `${months} Mon.`);
  if (km) p.push(dist(km, unit));
  return p.join(' | ') || 'kein Intervall';
}

export function cardInterval(entry, unit) {
  if (entry.manual) return 'Fälligkeit selbst festgelegt';
  const iv = entry.interval;
  if (!iv.active) return 'Intervall deaktiviert';
  if (entry.type.key === 'tire_change' && !iv.custom) return 'Saisonal (O bis O)';
  return `Intervall: ${intervalText(iv.km, iv.months, unit)}${iv.custom ? ' (individuell)' : ''}`;
}

// Abschnitte der Wartungsseite: steht an (Überfälliges zuerst), in Ordnung, noch nie erfasst.
export function maintSections(entries) {
  const tracked = entries.filter(e => e.tracked);
  const isDue = e => e.status === 'overdue' || e.status === 'soon';
  const isOpen = e => e.status === 'none' && !e.count;
  return {
    due: tracked.filter(isDue).sort((a, b) => URGENCY[a.status] - URGENCY[b.status]),
    fine: tracked.filter(e => !isDue(e) && !isOpen(e)),
    open: tracked.filter(isOpen),
  };
}

// [[Gruppe, Einträge]] in der Reihenfolge der API
export function groupEntries(entries) {
  const groups = new Map();
  for (const e of entries) {
    const g = e.type.group || 'Eigene Wartungen';
    if (!groups.has(g)) groups.set(g, []);
    groups.get(g).push(e);
  }
  return [...groups];
}

export const itemLabel = i => (i.typeKey === 'other' && i.title ? i.title : i.label);

export const performer = v => (v.performedBy === 'shop' ? v.shop || 'Werkstatt' : 'Selbst gemacht');

export function filterVisits(visits, query, typeId) {
  const q = query.trim().toLowerCase();
  return visits.filter(v => {
    if (typeId && !v.items.some(i => i.typeId === typeId)) return false;
    if (!q) return true;
    const text = [
      fdate(v.date), performer(v), v.invoice, v.notes,
      ...v.items.flatMap(i => [itemLabel(i), i.notes, i.oilSpec, i.oilNorm, SEASONS[i.tireSeason]]),
      ...v.parts.flatMap(p => [p.name, p.partNo]),
    ];
    return text.join(' ').toLowerCase().includes(q);
  });
}

const euro = cents => (cents == null ? '' : cents / 100);

let uid = 0;

export function emptyPosition(type, on = true) {
  return {
    uid: ++uid, typeId: type.id, typeKey: type.key, label: type.label, on, open: false,
    cost: '', title: '', tireSeason: '', tireSetId: null, oilSpec: '', oilLiters: '', oilNorm: '',
    dueDate: '', dueKm: '', notes: '', oldDueKm: null,
  };
}

function itemToPosition(item, unit) {
  return {
    ...emptyPosition({ id: item.typeId, key: item.typeKey, label: item.label }),
    cost: euro(item.costCents),
    title: item.title ?? '',
    tireSeason: item.tireSeason ?? '',
    tireSetId: item.tireSetId ?? '', // '' = bewusst ohne Zuordnung
    oilSpec: item.oilSpec ?? '',
    oilLiters: item.oilLiters ?? '',
    oilNorm: item.oilNorm ?? '',
    dueDate: item.dueDate ?? '',
    dueKm: kmToOdo(item.dueKm, unit) ?? '',
    notes: item.notes ?? '',
    open: !!(item.dueDate || item.dueKm != null || item.notes),
    oldDueKm: item.dueKm ?? null,
  };
}

export const emptyPart = () => ({ uid: ++uid, name: '', partNo: '', price: '' });
export const partToForm = p => ({ uid: ++uid, name: p.name ?? '', partNo: p.partNo ?? '', price: euro(p.priceCents) });

// visit = null: neuer Termin. entries: overview.types (überwachte Arten werden angeboten).
// todo: Vormerkung, deren Text in den neuen Termin übernommen wird.
// Eintrag aus "Andere Kosten" als Termin: Kosten und Titel wandern in die Position.
const EVENT_KEYS = { tire_change: 'tire_change', engine_oil: 'oil_change', spark_plugs: 'spark_plugs' };
function eventToVisit(e, entries) {
  const find = key => entries.find(x => !x.type.own && x.type.key === key)?.type;
  const type = find(EVENT_KEYS[e.type]) ?? find('other');
  const other = type.key === 'other';
  return {
    date: e.date, mileageKm: e.mileageKm, performedBy: 'self', shop: '', laborCents: null, invoice: '', parts: [],
    notes: [other ? '' : e.title, e.description, e.notes].filter(Boolean).join('\n'),
    items: [{ typeId: type.id, typeKey: type.key, label: type.label, title: other ? e.title : '', costCents: e.costCents }],
  };
}

export function visitForm({ visit, entries, unit, today, currentKm = null, lastVisit = null, visits = [], preTypeId = null, todo = null, event = null }) {
  if (event) return visitForm({ visit: eventToVisit(event, entries), entries, unit, today });
  // Vormerkung ohne Art: "Sonstiges" vorauswählen, damit ihr Titel übernommen wird.
  if (todo) preTypeId ??= entries.find(e => e.type.key === 'other')?.type.id ?? null;
  const positions = (visit?.items ?? []).map(i => itemToPosition(i, unit));
  const present = new Set(positions.map(p => p.typeId));
  for (const e of entries) {
    if (present.has(e.type.id) || !(e.tracked || e.type.id === preTypeId)) continue;
    const pos = withLastOil(emptyPosition(e.type, e.type.id === preTypeId), visits);
    if (pos.on && todo && pos.typeKey === 'other') pos.title = todo.title;
    if (pos.on) positions.unshift(pos);
    else positions.push(pos);
  }
  const base = visit ?? {
    date: today, mileageKm: currentKm || null, performedBy: lastVisit?.performedBy ?? 'self',
    shop: lastVisit?.shop ?? '', laborCents: null, invoice: '', notes: '', parts: [],
  };
  return {
    date: base.date,
    mileage: kmToOdo(base.mileageKm, unit) ?? '',
    oldMileageKm: base.mileageKm ?? null,
    performedBy: base.performedBy,
    shop: base.shop ?? '',
    labor: euro(base.laborCents),
    invoice: base.invoice ?? '',
    notes: todo ? [todo.title, todo.notes].filter(Boolean).join('\n') : (base.notes ?? ''),
    positions,
    parts: base.parts.map(partToForm),
  };
}

// Öl vom letzten Ölwechsel (visits: neueste zuerst).
export function withLastOil(pos, visits = []) {
  if (pos.typeKey !== 'oil_change') return pos;
  const last = visits.flatMap(v => v.items).find(i => i.typeKey === 'oil_change' && (i.oilSpec || i.oilLiters || i.oilNorm));
  return last ? { ...pos, oilSpec: last.oilSpec ?? '', oilLiters: last.oilLiters ?? '', oilNorm: last.oilNorm ?? '' } : pos;
}

const text = v => String(v ?? '').trim();

// Frühere Sammelarten der Bremsen: im Termin lassen sie sich genauer zuordnen.
const SPLIT = {
  brake_pads: ['brake_pads_front', 'brake_pads_rear', 'drum_brakes_front', 'drum_brakes_rear'],
  brake_discs: ['brake_discs_front', 'brake_discs_rear', 'drum_brakes_front', 'drum_brakes_rear'],
};
export const legacyType = type => !type.own && type.key in SPLIT;

// Arten, denen die Position einer Sammelart zugeordnet werden kann.
export const splitTargets = (pos, positions, types) =>
  types.filter(t => !t.own && SPLIT[pos.typeKey]?.includes(t.key) && !positions.some(p => p.on && p.typeId === t.id));

// Ordnet die Position um; ihre Angaben bleiben.
export function assignType(positions, pos, type) {
  const unused = positions.findIndex(p => !p.on && p.typeId === type.id);
  if (unused >= 0) positions.splice(unused, 1);
  Object.assign(pos, { typeId: type.id, typeKey: type.key, label: type.label });
}

// Angebot zum Antippen: überwachte Arten, Dringendes zuerst; more = alle übrigen passenden.
const URGENCY = { overdue: 0, soon: 1 };
export function visitChoices(entries, positions) {
  const free = entries.filter(e => !legacyType(e.type) && (e.type.key === 'other' || !positions.some(p => p.on && p.typeId === e.type.id)));
  const main = free.filter(e => e.tracked && e.type.key !== 'other');
  return {
    // Reparatur / Sonstiges steht immer bereit, am Ende.
    main: [...main.sort((a, b) => (URGENCY[a.status] ?? 2) - (URGENCY[b.status] ?? 2)), ...free.filter(e => e.type.key === 'other')],
    more: free.filter(e => !main.includes(e) && e.type.key !== 'other').sort((a, b) => b.applicable - a.applicable),
  };
}

export const TIRE_KEYS = ['tire_change', 'tire_replacement'];

// Gewählter Reifensatz; null = noch nicht gewählt, dann gilt beim Wechsel der Vorschlag.
export const effectiveTireSet = (pos, suggestedId) =>
  (TIRE_KEYS.includes(pos.typeKey) && (pos.tireSetId ?? (pos.typeKey === 'tire_change' ? suggestedId : null))) || null;

// form.odo: im Dialog gewählte Einheit, sonst die des Fahrzeugs.
export function toVisitInput(form, unit, suggestedId = null) {
  const shop = form.performedBy === 'shop';
  return {
    date: form.date,
    mileageKm: odoToKm(parseDecimal(form.mileage), form.odo ?? unit, form.oldMileageKm),
    performedBy: form.performedBy,
    shop: shop ? text(form.shop) : '',
    laborCents: shop ? toCents(form.labor) : null,
    invoice: text(form.invoice),
    notes: form.notes,
    items: form.positions.filter(p => p.on).map(p => ({
      typeId: p.typeId,
      title: p.typeKey === 'other' ? text(p.title) : '',
      costCents: toCents(p.cost),
      tireSeason: p.typeKey === 'tire_change' ? p.tireSeason || null : null,
      tireSetId: effectiveTireSet(p, suggestedId),
      oilSpec: p.typeKey === 'oil_change' ? text(p.oilSpec) : '',
      oilLiters: p.typeKey === 'oil_change' ? parseDecimal(p.oilLiters) : null,
      oilNorm: p.typeKey === 'oil_change' ? text(p.oilNorm) : '',
      dueDate: p.dueDate || null,
      dueKm: odoToKm(parseDecimal(p.dueKm), unit, p.oldDueKm),
      notes: p.notes,
    })),
    parts: form.parts
      .map(p => ({ name: text(p.name), partNo: text(p.partNo), priceCents: toCents(p.price) }))
      .filter(p => p.name || p.partNo || p.priceCents != null),
  };
}

export function validateVisit(input) {
  if (!input.date) return 'Bitte ein Datum angeben.';
  if (!input.items.length) return 'Bitte mindestens eine erledigte Wartung auswählen.';
  return '';
}

export function totalCents(input) {
  const sum = (rows, key) => rows.reduce((s, r) => s + (r[key] ?? 0), 0);
  return (input.laborCents ?? 0) + sum(input.items, 'costCents') + sum(input.parts, 'priceCents');
}

// Nicht blockierende Hinweise zum Termin (input: toVisitInput, today: JJJJ-MM-TT).
export function visitHints(input, today) {
  const hints = [];
  if (input.mileageKm == null) hints.push('Ohne Tachostand gibt es keine Fälligkeit nach Kilometern.');
  if (input.date > today) hints.push('Das Datum liegt in der Zukunft.');
  return hints;
}

// Arten, die der Auswahldialog anzeigt.
export const listedType = e => e.applicable || e.count > 0 || e.tracked;

// Neue Auswahl als typeIds; null = nichts geändert.
export function trackedSelection(entries, checked) {
  const on = e => !!checked[e.type.id];
  return entries.some(e => on(e) !== e.tracked) ? entries.filter(on).map(e => e.type.id) : null;
}

// Nach dem Neuladen nur Felder übernehmen, die nicht ungespeichert geändert wurden.
export const mergeForm = (current, before, after) =>
  Object.fromEntries(Object.keys(after).map(k => [k, current[k] === before[k] ? after[k] : current[k]]));

// Teile des jüngsten anderen Termins (visits: neueste zuerst) mit einer der Arten.
export function lastParts(visits, typeIds, currentId, have = []) {
  const prev = visits.find(v => v.id !== currentId && v.parts.length && v.items.some(i => typeIds.includes(i.typeId)));
  if (!prev) return null;
  const names = new Set(have.map(p => text(p.name)));
  return { date: prev.date, parts: prev.parts.filter(p => !names.has(text(p.name))) };
}

// Intervall-Strecken sind ganze km; unveränderte Anzeige behält den alten Wert.
export const intervalKmToForm = (km, unit) => (km == null ? '' : Math.round(unit === 'mi' ? km / MI : km));

export function intervalKmFromForm(value, unit, oldKm = null) {
  const v = parseDecimal(value);
  if (v == null) return null;
  if (oldKm != null && intervalKmToForm(oldKm, unit) === v) return oldKm;
  return Math.round(unit === 'mi' ? v * MI : v);
}

const months = v => {
  const n = parseDecimal(v);
  return n == null ? null : Math.round(n);
};

export function settingForm(entry, unit) {
  return {
    custom: entry.interval.custom,
    km: intervalKmToForm(entry.interval.km, unit),
    months: entry.interval.months ?? '',
    active: entry.interval.active,
    unrecorded: entry.unrecorded.own ?? '',
  };
}

// Die API ersetzt die ganze Einstellung: immer alle Felder senden.
export function toSettingInput(form, entry, unit) {
  return {
    tracked: entry.trackedOwn ?? null,
    intervalCustom: form.custom,
    intervalKm: form.custom ? intervalKmFromForm(form.km, unit, entry.interval.km) : null,
    intervalMonths: form.custom ? months(form.months) : null,
    active: form.active,
    unrecorded: form.unrecorded || null,
  };
}

export function toTypeInput(form, unit, oldKm = null) {
  return {
    label: text(form.label),
    intervalKm: intervalKmFromForm(form.km, unit, oldKm),
    intervalMonths: months(form.months),
  };
}
