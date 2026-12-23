// Fahrzeugauswahl für Dashboard, Tankbuch und Wartung: Hash-Route (#/<bereich>/<id>), sonst
// zuletzt gewähltes, sonst erstes Fahrzeug. Nur beim Aufbau einer Komponente aufrufen.
import { onMount } from 'svelte';
import { api } from './api.js';
import { go, route } from './router.svelte.js';
import { store } from './storage.js';
import { session, patchSettings } from './session.svelte.js';

const KEY = 'pistonary.tankbuch.car';

// Zuletzt gewähltes Fahrzeug (Server, sonst der alte Stand dieses Browsers), sonst
// das erste (cars darf nicht leer sein).
export function selectedCarId(cars) {
  const saved = Number(session.settings?.selectedCarId ?? store.get(KEY));
  return cars.some(c => c.id === saved) ? saved : cars[0].id;
}

export function carSelection(section) {
  let cars = $state([]);
  let loaded = $state(false);
  let error = $state('');

  const routeId = $derived(Number(route.path.match(new RegExp(`^/${section}/(\\d+)$`))?.[1]) || null);
  const carId = $derived.by(() => {
    if (!cars.length) return null;
    if (routeId && cars.some(c => c.id === routeId)) return routeId;
    return selectedCarId(cars);
  });
  const car = $derived(cars.find(c => c.id === carId) ?? null);

  onMount(async () => {
    try {
      cars = await api.get('/api/cars');
    } catch (e) {
      error = e.message;
    }
    loaded = true;
  });

  $effect(() => {
    if (carId != null && session.user && carId !== session.settings.selectedCarId) {
      // Fehler bleiben ohne Folge: die Auswahl gilt dann nur auf dieser Seite.
      patchSettings({ selectedCarId: carId }).catch(() => {});
    }
  });

  return {
    get cars() { return cars; },
    get loaded() { return loaded; },
    get error() { return error; },
    get carId() { return carId; },
    get car() { return car; },
    pick: id => go(`/${section}/${id}`),
    replace(updated) {
      cars = cars.map(c => (c.id === updated.id ? updated : c));
    },
  };
}
