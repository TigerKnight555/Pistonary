// Farben aus dem Foto des gewählten Fahrzeugs.
import { api } from './api.js';
import { carImageUrl } from './image.js';
import { extractColors } from './theme.js';

const cache = new Map();
// car: Name oder null (kein Fahrzeug), hasImage, colors: null = keine markante Farbe
let info = $state(null);
let seq = 0;

export const autoColor = {
  get info() {
    return info;
  },
};

export async function loadAutoColors(selectedCarId) {
  const mine = ++seq;
  const cars = await api.get('/api/cars');
  const car = cars.find(c => c.id === selectedCarId) ?? cars[0];
  const url = carImageUrl(car);
  if (url && !cache.has(url)) {
    try {
      cache.set(url, await extractColors(url));
    } catch {
      cache.set(url, null);
    }
  }
  if (mine !== seq) return undefined; // überholt
  info = { car: car ? `${car.manufacturer} ${car.model}` : null, hasImage: !!url, colors: url ? cache.get(url) : null };
  return info;
}
