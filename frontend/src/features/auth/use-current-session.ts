import { useQuery } from '@tanstack/react-query';
import { api } from '@/lib/api/client';
import { currentSessionKey } from './auth-state';

export function useCurrentSession() {
  return useQuery({
    queryKey: currentSessionKey,
    queryFn: api.me,
    retry: false,
    staleTime: 30_000,
  });
}
