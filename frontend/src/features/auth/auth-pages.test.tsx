import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { cleanup, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter, Route, Routes, useLocation } from 'react-router-dom';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, api } from '@/lib/api/client';
import { LoginPage } from './login-page';
import { SignupPage } from './signup-page';

vi.mock('@/lib/api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@/lib/api/client')>();
  return {
    ...actual,
    api: {
      ...actual.api,
      login: vi.fn(),
      me: vi.fn(),
      signup: vi.fn(),
    },
  };
});

const mockedApi = vi.mocked(api);

afterEach(() => {
  cleanup();
});

function LocationOutput() {
  const location = useLocation();
  return <p data-testid="location">{location.pathname + location.search}</p>;
}

function renderWithRouter(initialEntry: string) {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter
        future={{ v7_relativeSplatPath: true, v7_startTransition: true }}
        initialEntries={[initialEntry]}
      >
        <Routes>
          <Route path="/login" element={<LoginPage />} />
          <Route path="/signup" element={<SignupPage />} />
          <Route path="*" element={<LocationOutput />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe('LoginPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('logs in and follows a safe in-app redirect', async () => {
    const user = userEvent.setup();
    mockedApi.login.mockResolvedValue({
      user: { id: 'user-id', email: 'admin@example.com', role: 'admin' },
      csrfToken: 'login-response-token',
    });
    mockedApi.me.mockResolvedValue({
      user: { id: 'user-id', email: 'admin@example.com', role: 'admin' },
      csrfToken: 'csrf-from-me',
    });
    renderWithRouter('/login?redirect=%2Fadmin');

    await user.type(screen.getByLabelText('Email'), 'admin@example.com');
    await user.type(screen.getByLabelText('Password'), 'correct horse battery staple');
    await user.click(screen.getByRole('button', { name: 'Log in' }));

    expect(await screen.findByTestId('location')).toHaveTextContent('/admin');
    expect(mockedApi.me).toHaveBeenCalled();
  });

  it('shows a clear wrong-credentials message', async () => {
    const user = userEvent.setup();
    mockedApi.login.mockRejectedValue(new ApiError(401, 'invalid credentials'));
    renderWithRouter('/login');

    await user.type(screen.getByLabelText('Email'), 'student@example.com');
    await user.type(screen.getByLabelText('Password'), 'correct horse battery staple');
    await user.click(screen.getByRole('button', { name: 'Log in' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Email or password is incorrect.');
  });

  it('shows the Retry-After wait for rate limited logins', async () => {
    const user = userEvent.setup();
    mockedApi.login.mockRejectedValue(new ApiError(429, 'rate limited', 45));
    renderWithRouter('/login');

    await user.type(screen.getByLabelText('Email'), 'student@example.com');
    await user.type(screen.getByLabelText('Password'), 'correct horse battery staple');
    await user.click(screen.getByRole('button', { name: 'Log in' }));

    expect(await screen.findByRole('alert')).toHaveTextContent('Try again in 45 seconds.');
  });

  it('does not redirect to an external URL after login', async () => {
    const user = userEvent.setup();
    mockedApi.login.mockResolvedValue({
      user: { id: 'user-id', email: 'student@example.com', role: 'student' },
      csrfToken: 'unused-login-token',
    });
    mockedApi.me.mockResolvedValue({
      user: { id: 'user-id', email: 'student@example.com', role: 'student' },
      csrfToken: 'csrf-from-me',
    });
    renderWithRouter('/login?redirect=https%3A%2F%2Fevil.example');

    await user.type(screen.getByLabelText('Email'), 'student@example.com');
    await user.type(screen.getByLabelText('Password'), 'correct horse battery staple');
    await user.click(screen.getByRole('button', { name: 'Log in' }));

    expect(await screen.findByTestId('location')).toHaveTextContent('/');
  });
});

describe('SignupPage', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it('redirects to login with a success message', async () => {
    const user = userEvent.setup();
    mockedApi.signup.mockResolvedValue({
      user: { id: 'user-id', email: 'student@example.com', role: 'student' },
    });
    renderWithRouter('/signup');

    await user.type(screen.getByLabelText('Email'), 'student@example.com');
    await user.type(screen.getByLabelText('Password'), 'correct horse battery staple');
    await user.click(screen.getByRole('button', { name: 'Create account' }));

    await waitFor(() => expect(mockedApi.signup).toHaveBeenCalled());
    expect(await screen.findByRole('status')).toHaveTextContent(
      'Your account is ready. Log in to continue.',
    );
  });

  it('shows the existing-email response', async () => {
    const user = userEvent.setup();
    mockedApi.signup.mockRejectedValue(new ApiError(409, 'email exists'));
    renderWithRouter('/signup');

    await user.type(screen.getByLabelText('Email'), 'student@example.com');
    await user.type(screen.getByLabelText('Password'), 'correct horse battery staple');
    await user.click(screen.getByRole('button', { name: 'Create account' }));

    expect(await screen.findByRole('alert')).toHaveTextContent(
      'An account with this email already exists.',
    );
  });
});
