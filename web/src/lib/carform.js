// Umwandlung zwischen Formularwerten (Strings, Anzeige-Einheiten) und API-Daten.
import { UNREC } from './maint.js';
import { eur, fdate, num, parseDecimal, toCents, ps2kw, kw2ps, kmToOdo, odoToKm } from './format.js';

export function emptyForm(year = new Date().getFullYear(), odoUnit = 'km') {
  return {
    manufacturer: '', model: '', year: String(year), plate: '', power: '', powerUnit: 'PS',
    engineCcm: '', fuel: 'Benzin', transmission: 'Manuell', purchaseDate: '', odoUnit,
    mileage: '', notes: '', unrecordedDefault: 'purchase', tax: '', insurance: '', purchasePrice: '',
    vin: '', modelCode: '', engineCode: '', colorCode: '', colorName: '', catalogUrl: '',
  };
}

export function toForm(car) {
  return {
    manufacturer: car.manufacturer,
    model: car.model,
    year: car.year ?? '',
    plate: car.plate,
    power: car.powerPs == null ? '' : car.powerUnit === 'kW' ? ps2kw(car.powerPs) : car.powerPs,
    powerUnit: car.powerUnit,
    engineCcm: car.engineCcm ?? '',
    fuel: car.fuel,
    transmission: car.transmission,
    purchaseDate: car.purchaseDate ?? '',
    odoUnit: car.odoUnit,
    mileage: kmToOdo(car.mileageKm, car.odoUnit) ?? '',
    notes: car.notes,
    unrecordedDefault: car.unrecordedDefault,
    tax: car.taxCents == null ? '' : car.taxCents / 100,
    insurance: car.insuranceCents == null ? '' : car.insuranceCents / 100,
    purchasePrice: car.purchasePriceCents == null ? '' : car.purchasePriceCents / 100,
    vin: car.vin ?? '',
    modelCode: car.modelCode ?? '',
    engineCode: car.engineCode ?? '',
    colorCode: car.colorCode ?? '',
    colorName: car.colorName ?? '',
    catalogUrl: car.catalogUrl ?? '',
  };
}

const int = v => {
  const n = parseDecimal(v);
  return n == null ? null : Math.round(n);
};

// Wie odoToKm: zeigt das Formular noch den Anzeigewert des gespeicherten PS-Werts,
// bleibt dieser erhalten (kein Rundungsdrift PS <-> kW).
function powerToPs(v, unit, oldPs) {
  if (v == null) return null;
  const shown = oldPs == null ? null : unit === 'kW' ? ps2kw(oldPs) : oldPs;
  if (v === shown) return oldPs;
  return unit === 'kW' ? kw2ps(v) : Math.round(v);
}

// car: geladenes Fahrzeug beim Bearbeiten (hält unveränderte km und PS exakt).
// Das Backend lehnt unbekannte Felder ab, daher nur eine feste Whitelist
// (entspricht den JSON-Schlüsseln von cars.Input).
export function toInput(form, car = null) {
  return {
    manufacturer: String(form.manufacturer).trim(),
    model: String(form.model).trim(),
    year: int(form.year),
    powerPs: powerToPs(parseDecimal(form.power), form.powerUnit, car?.powerPs ?? null),
    powerUnit: form.powerUnit,
    fuel: form.fuel,
    transmission: form.transmission,
    engineCcm: int(form.engineCcm),
    mileageKm: odoToKm(parseDecimal(form.mileage), form.odoUnit, car?.mileageKm ?? null),
    odoUnit: form.odoUnit,
    plate: String(form.plate).trim(),
    notes: form.notes,
    taxCents: toCents(form.tax),
    insuranceCents: toCents(form.insurance),
    purchaseDate: form.purchaseDate || null,
    purchasePriceCents: toCents(form.purchasePrice),
    unrecordedDefault: form.unrecordedDefault || 'none',
    vin: form.vin,
    modelCode: form.modelCode,
    engineCode: form.engineCode,
    colorCode: form.colorCode,
    colorName: form.colorName,
    catalogUrl: String(form.catalogUrl).trim(),
  };
}

// Ausgefüllte Angaben als [Bezeichnung, Text] für die Übersicht.
export function carFacts(f) {
  const has = v => v !== '' && v != null;
  const money = v => (has(v) ? eur(toCents(v)) : '');
  return [
    ['Baujahr', has(f.year) ? String(f.year) : ''],
    ['Kennzeichen', f.plate],
    ['Leistung', has(f.power) ? `${num(parseDecimal(f.power))} ${f.powerUnit}` : ''],
    ['Hubraum', has(f.engineCcm) ? `${num(parseDecimal(f.engineCcm))} ccm` : ''],
    ['Kraftstoff', f.fuel],
    ['Getriebe', f.transmission],
    ['Gekauft am', f.purchaseDate ? fdate(f.purchaseDate) : ''],
    ['Kaufpreis', money(f.purchasePrice)],
    ['Tacho zeigt', f.odoUnit === 'mi' ? 'Meilen' : 'Kilometer'],
    ['Tachostand beim Kauf', has(f.mileage) ? `${num(parseDecimal(f.mileage))} ${f.odoUnit === 'mi' ? 'mi' : 'km'}` : ''],
    ['Kfz-Steuer pro Jahr', money(f.tax)],
    ['Versicherung pro Jahr', money(f.insurance)],
    ['Wartungen ohne Eintrag', UNREC[f.unrecordedDefault] ?? ''],
  ].filter(([, v]) => v);
}
