import { useQuery } from '@tanstack/react-query';
import { api } from '@/lib/api/client';

export function AdminPage() {
  const access = useQuery({
    queryKey: ['admin', 'access'],
    queryFn: api.adminAccess,
    retry: false,
  });
  if (access.isPending) {
    return (
      <p className="p-8 text-center" role="status">
        Checking admin access…
      </p>
    );
  }
  if (access.isError) {
    return (
      <p className="p-8 text-center text-red-700" role="alert">
        Admin access was denied.
      </p>
    );
  }
  return (
    <main className="mx-auto max-w-3xl px-6 py-16">
      <h1 className="text-3xl font-bold text-slate-950">Admin</h1>
      <p className="mt-3 text-slate-700">You have administrator access.</p>
    </main>
  );
}
