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

// Alle Requests senden JSON; das Backend verlangt den Content-Type für
// schreibende Requests (CSRF-Schutz).
async function request(method, url, body) {
  let res;
  try {
    res = await fetch(url, {
      method,
      credentials: 'same-origin',
      headers: { 'Content-Type': 'application/json' },
      body: body === undefined ? undefined : JSON.stringify(body),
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
  del: url => request('DELETE', url),
};
