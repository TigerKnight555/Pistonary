// FIN: lokale Hinweise und Auswertung der NHTSA-Antwort (vinData).
import { parseDecimal, num, ps2kw } from './format.js';

const WEIGHTS = [8, 7, 6, 5, 4, 3, 2, 10, 0, 9, 8, 7, 6, 5, 4, 3, 2];
const LETTERS = { A: 1, B: 2, C: 3, D: 4, E: 5, F: 6, G: 7, H: 8, J: 1, K: 2, L: 3, M: 4, N: 5, P: 7, R: 9, S: 2, T: 3, U: 4, V: 5, W: 6, X: 7, Y: 8, Z: 9 };
const YEAR_CODES = 'ABCDEFGHJKLMNPRSTVWXY123456789';
const MAKERS = {
  JT: 'Toyota (Japan)', '4T': 'Toyota (USA)', '5T': 'Toyota (USA)', '2T': 'Toyota (Kanada)', SB1: 'Toyota (Großbritannien)',
  VNK: 'Toyota (Frankreich)', WVW: 'Volkswagen', WBA: 'BMW', WDB: 'Mercedes-Benz', WDD: 'Mercedes-Benz', WAU: 'Audi',
  WP0: 'Porsche', VF1: 'Renault', ZFA: 'Fiat', TMB: 'Škoda', VSS: 'Seat', YV1: 'Volvo', '1FA': 'Ford (USA)',
  WF0: 'Ford (Deutschland)', '1G1': 'Chevrolet', JHM: 'Honda (Japan)', JN1: 'Nissan (Japan)', JM1: 'Mazda (Japan)',
  KMH: 'Hyundai', KNA: 'Kia', SAL: 'Land Rover',
};

export const cleanVin = v => String(v ?? '').replace(/\s/g, '').toUpperCase();

function region(c) {
  if (/[1-5]/.test(c)) return 'Nordamerika';
  if (/[A-H]/.test(c)) return 'Afrika';
  if (/[J-R]/.test(c)) return 'Asien';
  if (/[S-Z]/.test(c)) return 'Europa';
  if (/[67]/.test(c)) return 'Ozeanien';
  return 'Südamerika';
}

function checkDigit(vin) {
  let sum = 0;
  for (let i = 0; i < 17; i++) sum += (/\d/.test(vin[i]) ? Number(vin[i]) : LETTERS[vin[i]]) * WEIGHTS[i];
  return sum % 11 === 10 ? 'X' : String(sum % 11);
}

// Hinweise, keine Gewissheiten: Prüfziffer (Stelle 9) und Modelljahr (Stelle 10)
// sind nur bei Fahrzeugen für Nordamerika vorgeschrieben.
export function vinInfo(value, year, now = new Date().getFullYear()) {
  const vin = cleanVin(value);
  if (!/^[A-HJ-NPR-Z0-9]{17}$/.test(vin)) {
    return { ok: false, msg: 'Eine FIN hat genau 17 Zeichen aus Ziffern und Buchstaben, ohne I, O und Q.' };
  }
  const i = YEAR_CODES.indexOf(vin[9]);
  const years = i < 0 ? [] : [1980 + i, 2010 + i].filter(y => y <= now + 1);
  const near = Number(year) || now;
  const expected = checkDigit(vin);
  return {
    ok: true,
    northAmerica: /^[1-5]/.test(vin),
    check: vin[8] === expected,
    expected,
    region: region(vin[0]),
    maker: MAKERS[vin.slice(0, 3)] ?? MAKERS[vin.slice(0, 2)] ?? null,
    year: years.length ? years.reduce((a, b) => (Math.abs(b - near) < Math.abs(a - near) ? b : a)) : null,
  };
}

const DE = {
  Coupe: 'Coupé', Sedan: 'Limousine', 'Hatchback/Liftback/Notchback': 'Schräghecklimousine', Convertible: 'Cabrio',
  'Sport Utility Vehicle (SUV)/Multi-Purpose Vehicle (MPV)': 'SUV', Wagon: 'Kombi', Gasoline: 'Benzin', Electric: 'Elektro',
  'In-Line': 'Reihe', 'V-Shaped': 'V-Motor', 'Dual Overhead Cam (DOHC)': 'zwei obenliegende Nockenwellen (DOHC)',
  'Single Overhead Cam (SOHC)': 'eine obenliegende Nockenwelle (SOHC)', '4x2': 'Zweiradantrieb (4x2)', '4x4': 'Allrad (4x4)',
  'Front-Wheel Drive (FWD)': 'Frontantrieb', 'Rear-Wheel Drive (RWD)': 'Hinterradantrieb', 'All-Wheel Drive (AWD)': 'Allrad',
  'Driver Seat Only': 'nur Fahrerseite', '1st Row (Driver and Passenger)': 'Fahrer und Beifahrer', Manual: 'manuell',
  Automatic: 'Automatik', 'Electronic Fuel Injection': 'elektronische Einspritzung', 'PASSENGER CAR': 'Pkw',
  JAPAN: 'Japan', 'UNITED STATES (USA)': 'USA', CANADA: 'Kanada', GERMANY: 'Deutschland',
};
const de = v => DE[v] ?? v;
const join = (parts, sep = ', ') => parts.filter(Boolean).join(sep);

// SAE-hp (NHTSA) in metrische PS.
export const hpToPs = hp => Math.round(hp * 1.01387);
const positive = v => {
  const n = parseDecimal(v);
  return n > 0 ? n : null;
};

export function vinRows(d) {
  const hp = positive(d.EngineHP);
  const l = positive(d.DisplacementL);
  return [
    ['Fahrzeug', join([d.Make, d.Model, d.Series, d.Trim], ' ')],
    ['Modelljahr', d.ModelYear],
    ['Karosserie', join([de(d.BodyClass), d.Doors && `${d.Doors}-türig`])],
    ['Motor', join([d.EngineModel, l && `${num(l, 1)} l`, d.EngineCylinders && `${d.EngineCylinders} Zylinder`, de(d.EngineConfiguration)])],
    ['Ventiltrieb', de(d.ValveTrainDesign)],
    ['Leistung', hp && `${num(hp)} hp = ${num(hpToPs(hp))} PS / ${num(ps2kw(hpToPs(hp)))} kW`],
    ['Kraftstoff', join([de(d.FuelTypePrimary), de(d.OtherEngineInfo)])],
    ['Antrieb', de(d.DriveType)],
    ['Getriebe', join([de(d.TransmissionStyle), d.TransmissionSpeeds && `${d.TransmissionSpeeds} Gänge`])],
    ['Werk', join([d.PlantCompanyName, d.PlantCity, de(d.PlantCountry)])],
    ['Airbags vorn', de(d.AirBagLocFront)],
    ['Gurte', de(d.SeatBeltsAll)],
    ['Gewichtsklasse', d.GVWR],
  ].filter(([, v]) => v && v !== '0');
}

const FUELS = { Gasoline: 'Benzin', Diesel: 'Diesel', Electric: 'Elektro' };
const GEARS = { Automatic: 'Automatik', 'Manual/Standard': 'Manuell', Manual: 'Manuell' };

// Nur, was im Fahrzeug noch leer ist. key = Schlüssel von cars.Input.
export function vinApplyPlan(car, d) {
  if (!d) return [];
  const hp = positive(d.EngineHP);
  const year = positive(d.ModelYear);
  const ccm = positive(d.DisplacementCC);
  return [
    { key: 'year', label: 'Baujahr', value: year >= 1885 && year <= 2100 ? Math.round(year) : null },
    { key: 'engineCcm', label: 'Hubraum (ccm)', value: ccm && Math.round(ccm) },
    { key: 'powerPs', label: 'Leistung (PS)', value: hp && hpToPs(hp) },
    { key: 'fuel', label: 'Kraftstoff', value: FUELS[d.FuelTypePrimary] },
    { key: 'transmission', label: 'Getriebe', value: GEARS[d.TransmissionStyle] },
    { key: 'engineCode', label: 'Motorcode', value: d.EngineModel?.toUpperCase().slice(0, 60) },
  ].filter(x => x.value && (car[x.key] == null || car[x.key] === ''));
}

// Abweichungen werden angezeigt, nie überschrieben.
export function vinDiffs(car, d) {
  if (!d) return [];
  const hp = positive(d.EngineHP);
  const year = positive(d.ModelYear);
  const out = [];
  if (hp && car.powerPs && Math.abs(hpToPs(hp) - car.powerPs) > 3) out.push(`Leistung: eingetragen ${car.powerPs} PS, laut FIN ${hpToPs(hp)} PS`);
  if (year && car.year && year !== car.year) out.push(`Baujahr: eingetragen ${car.year}, laut FIN ${year}`);
  if (d.EngineModel && car.engineCode && !car.engineCode.toUpperCase().startsWith(d.EngineModel.toUpperCase())) {
    out.push(`Motorcode: eingetragen ${car.engineCode}, laut FIN ${d.EngineModel}`);
  }
  return out;
}
