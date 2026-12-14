import { afterEach, describe, expect, it, vi } from 'vitest';
import { cleanup, render, screen } from '@testing-library/react';
import { StatusPage } from './status-page';

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

describe('StatusPage', () => {
  it('reports health and readiness from the API', async () => {
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(new Response(JSON.stringify({ status: 'ok' }), { status: 200 }))
      .mockResolvedValueOnce(new Response(JSON.stringify({ status: 'ready' }), { status: 200 }));
    vi.stubGlobal('fetch', fetchMock);

    render(<StatusPage />);

    expect(await screen.findAllByText('Available')).toHaveLength(2);
    expect(fetchMock).toHaveBeenNthCalledWith(1, '/api/health', expect.any(Object));
    expect(fetchMock).toHaveBeenNthCalledWith(2, '/api/ready', expect.any(Object));
  });

  it('shows an error state when an API check fails', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new Error('request timed out')));

    render(<StatusPage />);

    expect(await screen.findAllByText('Unavailable — request failed or timed out')).toHaveLength(2);
  });
});
