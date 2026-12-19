import { afterEach, describe, expect, it, vi } from 'vitest';
import { api, authUnauthorizedEvent } from './client';

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

describe('auth API client', () => {
  it('keeps the CSRF token from /me in memory and sends it on logout', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            user: { id: 'user-id', email: 'student@example.com', role: 'student' },
            csrfToken: 'csrf-from-me',
          }),
          { status: 200 },
        ),
      )
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);
    const storageWrite = vi.spyOn(Storage.prototype, 'setItem');

    await api.me();
    await api.logout();

    expect(fetchMock.mock.calls[1][1]).toMatchObject({
      method: 'POST',
      credentials: 'same-origin',
    });
    expect(new Headers(fetchMock.mock.calls[1][1]?.headers).get('X-CSRF-Token')).toBe(
      'csrf-from-me',
    );
    expect(storageWrite).not.toHaveBeenCalled();
  });

  it('centrally clears the token and emits an event on unauthorized responses', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            user: { id: 'user-id', email: 'student@example.com', role: 'student' },
            csrfToken: 'csrf-from-me',
          }),
          { status: 200 },
        ),
      )
      .mockResolvedValueOnce(
        new Response(JSON.stringify({ error: { code: 'unauthorized', message: 'expired' } }), {
          status: 401,
        }),
      )
      .mockResolvedValueOnce(new Response(null, { status: 204 }));
    vi.stubGlobal('fetch', fetchMock);
    const unauthorized = vi.fn();
    window.addEventListener(authUnauthorizedEvent, unauthorized);

    await api.me();
    await expect(api.adminAccess()).rejects.toMatchObject({ status: 401 });
    await api.logout();

    expect(unauthorized).toHaveBeenCalledOnce();
    expect(new Headers(fetchMock.mock.calls[2][1]?.headers).get('X-CSRF-Token')).toBeNull();
    window.removeEventListener(authUnauthorizedEvent, unauthorized);
  });
});
