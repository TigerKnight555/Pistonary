// Umwandlung zwischen Formularwerten (Strings, Anzeige-Einheiten) und API-Daten.
import { parseDecimal, ps2kw, kw2ps, kmToOdo, odoToKm } from './format.js';

export function emptyForm(year = new Date().getFullYear()) {
  return {
    manufacturer: '', model: '', year: String(year), plate: '', power: '', powerUnit: 'PS',
    engineCcm: '', fuel: 'Benzin', transmission: 'Manuell', purchaseDate: '', odoUnit: 'km',
    mileage: '', notes: '',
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
  };
}

const int = v => {
  const n = parseDecimal(v);
  return n == null ? null : Math.round(n);
};

// car: geladenes Fahrzeug beim Bearbeiten. Felder, die das Formular nicht
// zeigt (z. B. Steuer), werden unverändert mitgeschickt.
export function toInput(form, car = null) {
  let base = {};
  if (car) {
    const { id, ownerId, createdAt, ...rest } = car;
    base = rest;
  }
  const power = parseDecimal(form.power);
  return {
    ...base,
    manufacturer: String(form.manufacturer).trim(),
    model: String(form.model).trim(),
    year: int(form.year),
    plate: String(form.plate).trim(),
    powerPs: power == null ? null : form.powerUnit === 'kW' ? kw2ps(power) : Math.round(power),
    powerUnit: form.powerUnit,
    engineCcm: int(form.engineCcm),
    fuel: form.fuel,
    transmission: form.transmission,
    purchaseDate: form.purchaseDate || null,
    odoUnit: form.odoUnit,
    mileageKm: odoToKm(parseDecimal(form.mileage), form.odoUnit, car?.mileageKm ?? null),
    notes: form.notes,
  };
}
