import { useEffect, useState } from 'react';
import { api } from '@/lib/api/client';
import { Button } from '@/components/ui/button';

type CheckState = 'checking' | 'ok' | 'failed';

export function StatusPage() {
  const [health, setHealth] = useState<CheckState>('checking');
  const [ready, setReady] = useState<CheckState>('checking');

  async function refresh() {
    setHealth('checking');
    setReady('checking');
    const [healthResult, readyResult] = await Promise.allSettled([api.health(), api.ready()]);
    setHealth(healthResult.status === 'fulfilled' ? 'ok' : 'failed');
    setReady(readyResult.status === 'fulfilled' ? 'ok' : 'failed');
  }

  useEffect(() => {
    void refresh();
  }, []);

  return (
    <main className="mx-auto max-w-3xl px-6 py-16">
      <p className="mb-3 text-sm font-semibold uppercase tracking-[0.2em] text-blue-700">
        Kodnavis foundation
      </p>
      <h1 className="text-4xl font-bold tracking-tight text-slate-950">Service status</h1>
      <p className="mt-3 text-slate-600">A quick view of the API and database connection.</p>
      <section aria-label="Service checks" className="mt-10 grid gap-4 sm:grid-cols-2">
        <StatusCard label="API health" state={health} />
        <StatusCard label="Database readiness" state={ready} />
      </section>
      <Button className="mt-7" onClick={() => void refresh()}>
        Check again
      </Button>
    </main>
  );
}

function StatusCard({ label, state }: { label: string; state: CheckState }) {
  const text =
    state === 'checking'
      ? 'Checking…'
      : state === 'ok'
        ? 'Available'
        : 'Unavailable — request failed or timed out';
  return (
    <article className="rounded-xl border border-slate-200 bg-white p-5 shadow-sm">
      <h2 className="font-semibold text-slate-900">{label}</h2>
      <p
        role="status"
        className={`mt-2 text-sm ${state === 'failed' ? 'text-red-700' : 'text-slate-600'}`}
      >
        {text}
      </p>
    </article>
  );
}
