import type { paths } from './schema';

type Health = paths['/health']['get']['responses'][200]['content']['application/json'];
type Ready = paths['/ready']['get']['responses'][200]['content']['application/json'];

async function get<T>(path: string): Promise<T> {
  const response = await fetch(`/api${path}`, {
    headers: { Accept: 'application/json' },
    signal: AbortSignal.timeout(5000),
  });
  if (!response.ok) throw new Error(`${path} returned ${response.status}`);
  return response.json() as Promise<T>;
}

export const api = {
  health: () => get<Health>('/health'),
  ready: () => get<Ready>('/ready'),
};
