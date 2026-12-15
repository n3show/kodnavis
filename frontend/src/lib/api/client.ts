import type { components, paths } from './schema';

type Health = paths['/health']['get']['responses'][200]['content']['application/json'];
type Ready = paths['/ready']['get']['responses'][200]['content']['application/json'];
type Credentials = components['schemas']['CredentialsRequest'];
type SignupResponse = components['schemas']['SignupResponse'];
type SessionResponse = components['schemas']['SessionResponse'];

export const authUnauthorizedEvent = 'kodnavis:auth-unauthorized';

export class ApiError extends Error {
  constructor(
    readonly status: number,
    message: string,
    readonly retryAfter: number | null = null,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

let csrfToken: string | null = null;

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method ?? 'GET').toUpperCase();
  const headers = new Headers(init.headers);
  headers.set('Accept', 'application/json');
  if (init.body) headers.set('Content-Type', 'application/json');
  if (!['GET', 'HEAD', 'OPTIONS'].includes(method) && csrfToken) {
    headers.set('X-CSRF-Token', csrfToken);
  }

  const response = await fetch(`/api${path}`, {
    ...init,
    method,
    headers,
    credentials: 'same-origin',
    signal: AbortSignal.timeout(5000),
  });
  if (response.status === 401 && path !== '/auth/login') {
    csrfToken = null;
    window.dispatchEvent(new Event(authUnauthorizedEvent));
  }
  if (!response.ok) {
    const body = await response.json().catch(() => undefined);
    const message = getErrorMessage(body) ?? `Request failed (${response.status})`;
    const retryAfter = parseRetryAfter(response.headers.get('Retry-After'));
    throw new ApiError(response.status, message, retryAfter);
  }
  if (response.status === 204) return undefined as T;

  const body: unknown = await response.json();
  if (path === '/auth/me') {
    csrfToken = (body as SessionResponse).csrfToken;
  }
  return body as T;
}

function getErrorMessage(body: unknown): string | null {
  if (typeof body !== 'object' || body === null || !('error' in body)) return null;
  const error = body.error;
  if (typeof error !== 'object' || error === null || !('message' in error)) return null;
  return typeof error.message === 'string' ? error.message : null;
}

function parseRetryAfter(value: string | null): number | null {
  if (!value) return null;
  const seconds = Number(value);
  return Number.isFinite(seconds) && seconds >= 0 ? seconds : null;
}

export const api = {
  health: () => request<Health>('/health'),
  ready: () => request<Ready>('/ready'),
  signup: (credentials: Credentials) =>
    request<SignupResponse>('/auth/signup', {
      method: 'POST',
      body: JSON.stringify(credentials),
    }),
  login: (credentials: Credentials) =>
    request<SessionResponse>('/auth/login', {
      method: 'POST',
      body: JSON.stringify(credentials),
    }),
  me: async (): Promise<SessionResponse | null> => {
    try {
      return await request<SessionResponse>('/auth/me');
    } catch (error) {
      if (error instanceof ApiError && error.status === 401) return null;
      throw error;
    }
  },
  logout: () =>
    request<void>('/auth/logout', { method: 'POST' }).then(() => {
      csrfToken = null;
    }),
  adminAccess: async (): Promise<true> => {
    await request<void>('/admin/access');
    return true;
  },
};
