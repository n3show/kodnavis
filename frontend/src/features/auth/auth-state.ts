import { ApiError } from '@/lib/api/client';

export const currentSessionKey = ['auth', 'me'] as const;

export function getSafeInAppPath(candidate: unknown, origin = window.location.origin): string {
  if (
    typeof candidate !== 'string' ||
    !candidate.startsWith('/') ||
    candidate.startsWith('//') ||
    candidate.includes('\\')
  ) {
    return '/';
  }
  try {
    const url = new URL(candidate, origin);
    if (url.origin !== origin) return '/';
    return `${url.pathname}${url.search}${url.hash}`;
  } catch {
    return '/';
  }
}

export function authErrorMessage(error: unknown, action: 'login' | 'signup'): string {
  if (error instanceof ApiError) {
    if (error.status === 401 && action === 'login') {
      return 'Email or password is incorrect.';
    }
    if (error.status === 409 && action === 'signup') {
      return 'An account with this email already exists. Try logging in instead.';
    }
    if (error.status === 429) {
      return error.retryAfter === null
        ? 'Too many attempts. Try again later.'
        : `Too many attempts. Try again in ${error.retryAfter} seconds.`;
    }
    if (error.status === 503) return 'Authentication is busy. Please try again shortly.';
  }
  return action === 'login'
    ? 'Could not log in. Please try again.'
    : 'Could not create your account. Please try again.';
}
