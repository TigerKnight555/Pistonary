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

const AUTH_PROBES = ['/api/auth/me', '/api/auth/login'];

// Das Backend verlangt für schreibende Requests den Content-Type JSON
// (CSRF-Schutz); nur Uploads (file) senden den Typ der Datei.
async function request(method, url, body, file) {
  let res;
  try {
    res = await fetch(url, {
      method,
      credentials: 'same-origin',
      headers: { 'Content-Type': file ? file.type : 'application/json' },
      body: file ?? (body === undefined ? undefined : JSON.stringify(body)),
    });
  } catch {
    throw new ApiError(0, 'Server nicht erreichbar.');
  }
  const data = res.status === 204 ? null : await res.json().catch(() => null);
  if (!res.ok) {
    if (res.status === 401 && !AUTH_PROBES.includes(url) && unauthorizedHandler) unauthorizedHandler();
    throw new ApiError(res.status, data?.error || `Fehler ${res.status}`);
  }
  return data;
}

export const api = {
  get: url => request('GET', url),
  post: (url, body = {}) => request('POST', url, body),
  put: (url, body) => request('PUT', url, body),
  patch: (url, body) => request('PATCH', url, body),
  del: (url, body) => request('DELETE', url, body),
  upload: (url, file) => request('PUT', url, undefined, file),
  uploadNew: (url, file) => request('POST', url, undefined, file),
  // Sicherung hochladen; der Typ steht fest, weil Browser .zip verschieden melden.
  uploadZip: (url, file) => request('POST', url, undefined, new Blob([file], { type: 'application/zip' })),
};
