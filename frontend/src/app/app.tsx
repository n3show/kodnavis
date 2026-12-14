import { useEffect, useState } from 'react';
import { QueryClient, QueryClientProvider, useQueryClient } from '@tanstack/react-query';
import {
  BrowserRouter,
  Link,
  Navigate,
  Outlet,
  Route,
  Routes,
  useLocation,
  useNavigate,
} from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { AdminGuard } from '@/features/auth/admin-guard';
import { AdminPage } from '@/features/auth/admin-page';
import { LoginPage } from '@/features/auth/login-page';
import { SignupPage } from '@/features/auth/signup-page';
import { currentSessionKey } from '@/features/auth/auth-state';
import { useCurrentSession } from '@/features/auth/use-current-session';
import { api, authUnauthorizedEvent } from '@/lib/api/client';
import { StatusPage } from '@/features/status/status-page';

function AuthEvents() {
  const queryClient = useQueryClient();
  const location = useLocation();
  const navigate = useNavigate();

  useEffect(() => {
    function handleUnauthorized() {
      queryClient.setQueryData(currentSessionKey, null);
      if (location.pathname.startsWith('/admin')) {
        const from = `${location.pathname}${location.search}${location.hash}`;
        navigate('/login', { replace: true, state: { from } });
      }
    }
    window.addEventListener(authUnauthorizedEvent, handleUnauthorized);
    return () => window.removeEventListener(authUnauthorizedEvent, handleUnauthorized);
  }, [location.hash, location.pathname, location.search, navigate, queryClient]);

  return null;
}

function AppLayout() {
  const queryClient = useQueryClient();
  const navigate = useNavigate();
  const session = useCurrentSession();
  const [logoutError, setLogoutError] = useState(false);
  const logout = async () => {
    setLogoutError(false);
    try {
      await api.logout();
      queryClient.setQueryData(currentSessionKey, null);
      navigate('/login', { replace: true });
    } catch {
      // The central API handler clears the session cache and handles unauthorized responses.
      setLogoutError(true);
    }
  };

  return (
    <>
      <header className="border-b border-slate-200 bg-white">
        <nav
          aria-label="Main navigation"
          className="mx-auto flex max-w-5xl items-center justify-between gap-4 px-6 py-4"
        >
          <Link className="font-bold text-slate-950" to="/">
            Kodnavis
          </Link>
          <div className="flex items-center gap-4">
            {session.data ? (
              <>
                <span className="hidden text-sm text-slate-700 sm:inline">
                  {session.data.user.email}
                </span>
                {session.data.user.role === 'admin' && (
                  <Link className="text-sm font-medium underline" to="/admin">
                    Admin
                  </Link>
                )}
                <Button onClick={() => void logout()} variant="outline">
                  Log out
                </Button>
              </>
            ) : (
              <>
                <Link className="text-sm font-medium underline" to="/login">
                  Log in
                </Link>
                <Link className="text-sm font-medium underline" to="/signup">
                  Sign up
                </Link>
              </>
            )}
          </div>
        </nav>
      </header>
      {logoutError && (
        <p className="mx-auto max-w-5xl px-6 pt-3 text-sm text-red-700" role="alert">
          Could not log out. Please try again.
        </p>
      )}
      <Outlet />
    </>
  );
}

export default function App() {
  const [queryClient] = useState(
    () =>
      new QueryClient({
        defaultOptions: { queries: { retry: false } },
      }),
  );

  return (
    <QueryClientProvider client={queryClient}>
      <BrowserRouter>
        <AuthEvents />
        <Routes>
          <Route element={<AppLayout />}>
            <Route index element={<StatusPage />} />
            <Route path="login" element={<LoginPage />} />
            <Route path="signup" element={<SignupPage />} />
            <Route element={<AdminGuard />}>
              <Route path="admin" element={<AdminPage />} />
            </Route>
            <Route path="*" element={<Navigate to="/" replace />} />
          </Route>
        </Routes>
      </BrowserRouter>
    </QueryClientProvider>
  );
}
