export class ApiError extends Error {
  constructor(status, message) {
    super(message);
    this.status = status;
  }
}

let unauthorizedHandler = null;
// Wird bei 401 aufgerufen (Sitzung abgelaufen), außer bei der Anmeldeprüfung selbst.
export function onUnauthorized(fn) {
  unauthorizedHandler = fn;
}

// Lese-Speicher für offline (offline.svelte.js) und der Empfänger der
// Rückgängig-Schlüssel (undo.svelte.js); ohne beides bleibt alles beim Alten.
let cache = null;
export function useReadCache(c) {
  cache = c;
}
let undoHandler = null;
export function onUndoable(fn) {
  undoHandler = fn;
}

// Keine Antwort vom Server: kein Netz oder ein Proxy ohne Server dahinter.
export const unreachable = status => status === 0 || status === 502 || status === 504;

const AUTH_PROBES = ['/api/auth/me', '/api/auth/login'];

// Das Backend verlangt für schreibende Requests den Content-Type JSON
// (CSRF-Schutz); nur Uploads (file) senden den Typ der Datei.
async function request(method, url, body, file, live = false) {
  const reads = method === 'GET' && !live ? cache : null;
  const ticket = reads?.ticket();
  const offline = async error => {
    const hit = await reads?.load(url);
    if (hit) return hit.data;
    throw error;
  };
  let res;
  try {
    res = await fetch(url, {
      method,
      credentials: 'same-origin',
      headers: { 'Content-Type': file ? file.type : 'application/json' },
      body: file ?? (body === undefined ? undefined : JSON.stringify(body)),
    });
  } catch {
    return offline(new ApiError(0, 'Server nicht erreichbar.'));
  }
  const data = res.status === 204 ? null : await res.json().catch(() => null);
  if (!res.ok) {
    if (res.status === 401 && !AUTH_PROBES.includes(url) && unauthorizedHandler) unauthorizedHandler();
    const error = new ApiError(res.status, data?.error || `Fehler ${res.status}`);
    if (unreachable(res.status)) return offline(error);
    throw error;
  }
  reads?.save(url, data, ticket);
  const token = method === 'DELETE' && res.headers.get('X-Undo-Token');
  if (token) undoHandler?.(token);
  return data;
}

export const api = {
  get: url => request('GET', url),
  // Nur vom Server, nie aus dem Offline-Speicher.
  live: url => request('GET', url, undefined, undefined, true),
  post: (url, body = {}) => request('POST', url, body),
  put: (url, body) => request('PUT', url, body),
  patch: (url, body) => request('PATCH', url, body),
  del: (url, body) => request('DELETE', url, body),
  upload: (url, file) => request('PUT', url, undefined, file),
  uploadNew: (url, file) => request('POST', url, undefined, file),
  // Sicherung hochladen; der Typ steht fest, weil Browser .zip verschieden melden.
  uploadZip: (url, file) => request('POST', url, undefined, new Blob([file], { type: 'application/zip' })),
};
