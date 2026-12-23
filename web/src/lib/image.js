// Fahrzeugbild: reine Helfer und das Verkleinern im Browser.
export const MAX_WIDTH = 1600;
export const MAX_HEIGHT = 1200;
export const UNREADABLE = 'Das Bild kann in diesem Browser nicht gelesen werden. Bitte ein JPEG oder PNG wählen.';

// Größe nach dem Verkleinern: Seitenverhältnis bleibt, nie vergrößern.
export function fitSize(width, height, maxWidth = MAX_WIDTH, maxHeight = MAX_HEIGHT) {
  const f = Math.min(1, maxWidth / width, maxHeight / height);
  return { width: Math.max(1, Math.round(width * f)), height: Math.max(1, Math.round(height * f)) };
}

export const NO_SIZE = 'Das Bild hat keine Breite oder Höhe und kann nicht verwendet werden.';

// Zielgröße für das gelesene Bild; Bilder ohne Maße (z. B. manche SVGs) gehen nicht.
export function targetSize({ width, height }, maxWidth = MAX_WIDTH, maxHeight = MAX_HEIGHT) {
  if (!(width > 0 && height > 0)) throw new Error(NO_SIZE);
  return fitSize(width, height, maxWidth, maxHeight);
}

// Die Version in der Adresse wechselt mit jedem neuen Bild, so zeigt der Browser
// sofort das neue und darf es dauerhaft zwischenspeichern.
export function carImageUrl(car) {
  return car?.imageVersion == null ? null : `/api/cars/${car.id}/image?v=${car.imageVersion}`;
}

// Speichert ein neu angelegtes Fahrzeug samt Bild. Scheitert nur der Upload,
// trägt der Fehler die carId: der nächste Versuch gibt sie als id mit und legt
// das Fahrzeug nicht noch einmal an.
export async function saveNewCar(api, { id = null, input, image = null }) {
  let carId = id;
  if (carId == null) carId = (await api.post('/api/cars', input)).id;
  else await api.put(`/api/cars/${carId}`, input);
  if (image) {
    try {
      await api.upload(`/api/cars/${carId}/image`, image);
    } catch (e) {
      const err = new Error(`Das Fahrzeug wurde angelegt, aber das Bild nicht hochgeladen: ${e.message} Erneutes Speichern versucht es noch einmal.`);
      err.carId = carId;
      throw err;
    }
  }
  return carId;
}

async function decode(file) {
  try {
    return await createImageBitmap(file, { imageOrientation: 'from-image' });
  } catch {
    // Manche Formate (z. B. HEIC in Safari) lädt nur ein <img>.
    const url = URL.createObjectURL(file);
    try {
      const img = new Image();
      img.src = url;
      await img.decode();
      return img;
    } finally {
      URL.revokeObjectURL(url);
    }
  }
}

// Verkleinert die gewählte Datei im Browser und liefert ein JPEG.
export async function shrinkImage(file, maxWidth = MAX_WIDTH, maxHeight = MAX_HEIGHT) {
  let source;
  try {
    source = await decode(file);
  } catch {
    throw new Error(UNREADABLE);
  }
  const { width, height } = targetSize(source, maxWidth, maxHeight);
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  const ctx = canvas.getContext('2d');
  ctx.fillStyle = '#fff'; // Transparenz wird weiß
  ctx.fillRect(0, 0, width, height);
  ctx.imageSmoothingQuality = 'high';
  ctx.drawImage(source, 0, 0, width, height);
  source.close?.();
  const blob = await new Promise(resolve => canvas.toBlob(resolve, 'image/jpeg', 0.85));
  if (!blob) throw new Error(UNREADABLE);
  return blob;
}
