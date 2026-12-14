import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, render, screen } from '@testing-library/react';
import { MemoryRouter, Route, Routes } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { api } from '@/lib/api/client';
import { AdminGuard } from './admin-guard';

vi.mock('@/lib/api/client', () => ({
  api: {
    me: vi.fn(),
    adminAccess: vi.fn(),
  },
}));

const mockedApi = vi.mocked(api);

afterEach(() => {
  cleanup();
});

function renderAdminRoute() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter
        future={{ v7_relativeSplatPath: true, v7_startTransition: true }}
        initialEntries={['/admin']}
      >
        <Routes>
          <Route path="/login" element={<p>Login page</p>} />
          <Route element={<AdminGuard />}>
            <Route path="/admin" element={<p>Admin content</p>} />
          </Route>
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('AdminGuard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('redirects an anonymous visitor to login', async () => {
    mockedApi.me.mockResolvedValue(null);
    renderAdminRoute();

    expect(await screen.findByText('Login page')).toBeInTheDocument();
    expect(screen.queryByText('Admin content')).not.toBeInTheDocument();
  });

  it('denies a signed-in student', async () => {
    mockedApi.me.mockResolvedValue({
      user: { id: 'student-id', email: 'student@example.com', role: 'student' },
      csrfToken: 'csrf-token',
    });
    renderAdminRoute();

    expect(await screen.findByRole('heading', { name: 'Access denied' })).toBeInTheDocument();
    expect(screen.queryByText('Admin content')).not.toBeInTheDocument();
  });

  it('renders the protected route for an admin', async () => {
    mockedApi.me.mockResolvedValue({
      user: { id: 'admin-id', email: 'admin@example.com', role: 'admin' },
      csrfToken: 'csrf-token',
    });
    renderAdminRoute();

    expect(await screen.findByText('Admin content')).toBeInTheDocument();
  });
});
