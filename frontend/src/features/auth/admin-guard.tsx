import { Navigate, Outlet, useLocation } from 'react-router-dom';
import { useCurrentSession } from './use-current-session';

export function AdminGuard() {
  const location = useLocation();
  const session = useCurrentSession();
  if (session.isPending) {
    return (
      <p className="p-8 text-center" role="status">
        Checking access…
      </p>
    );
  }
  if (session.isError) {
    return (
      <p className="p-8 text-center text-red-700" role="alert">
        Could not check your access. Please try again.
      </p>
    );
  }
  if (!session.data) {
    const from = `${location.pathname}${location.search}${location.hash}`;
    return <Navigate to="/login" replace state={{ from }} />;
  }
  if (session.data.user.role !== 'admin') {
    return (
      <main className="mx-auto max-w-2xl px-6 py-16">
        <h1 className="text-3xl font-bold text-slate-950">Access denied</h1>
        <p className="mt-3 text-slate-700">This area is available to administrators only.</p>
      </main>
    );
  }
  return <Outlet />;
}
