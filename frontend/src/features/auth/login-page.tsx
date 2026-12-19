import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { Link, useLocation, useNavigate, useSearchParams } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { api } from '@/lib/api/client';
import { authErrorMessage, currentSessionKey, getSafeInAppPath } from './auth-state';
import { credentialsSchema, type CredentialsForm } from './auth-schema';

export function LoginPage() {
  const navigate = useNavigate();
  const location = useLocation();
  const [searchParams] = useSearchParams();
  const queryClient = useQueryClient();
  const form = useForm<CredentialsForm>({ resolver: zodResolver(credentialsSchema) });
  const login = useMutation({
    mutationFn: api.login,
    onSuccess: async () => {
      await queryClient.cancelQueries({ queryKey: currentSessionKey });
      const session = await api.me();
      queryClient.setQueryData(currentSessionKey, session);
      if (!session) {
        form.setError('root', {
          message: 'Your session could not be confirmed. Please try again.',
        });
        return;
      }
      const redirect = readRedirect(location.state, searchParams.get('redirect'));
      navigate(getSafeInAppPath(redirect), { replace: true });
    },
    onError: (error) => {
      form.setError('root', { message: authErrorMessage(error, 'login') });
    },
  });
  const successMessage = readSuccessMessage(location.state);

  return (
    <main className="mx-auto max-w-md px-6 py-12">
      <Card>
        <CardHeader>
          <CardTitle>Log in</CardTitle>
          <CardDescription>Use your Kodnavis account to continue learning.</CardDescription>
        </CardHeader>
        <CardContent>
          {successMessage && (
            <p className="mb-4 text-sm text-green-800" role="status">
              {successMessage}
            </p>
          )}
          <form
            className="space-y-5"
            noValidate
            onSubmit={form.handleSubmit((credentials) => login.mutate(credentials))}
          >
            <div className="space-y-2">
              <Label htmlFor="login-email">Email</Label>
              <Input
                autoComplete="email"
                id="login-email"
                type="email"
                {...form.register('email')}
                aria-invalid={Boolean(form.formState.errors.email)}
                aria-describedby={form.formState.errors.email ? 'login-email-error' : undefined}
              />
              {form.formState.errors.email && (
                <p className="text-sm text-red-700" id="login-email-error" role="alert">
                  {form.formState.errors.email.message}
                </p>
              )}
            </div>
            <div className="space-y-2">
              <Label htmlFor="login-password">Password</Label>
              <Input
                autoComplete="current-password"
                id="login-password"
                type="password"
                {...form.register('password')}
                aria-invalid={Boolean(form.formState.errors.password)}
                aria-describedby={
                  form.formState.errors.password ? 'login-password-error' : undefined
                }
              />
              {form.formState.errors.password && (
                <p className="text-sm text-red-700" id="login-password-error" role="alert">
                  {form.formState.errors.password.message}
                </p>
              )}
            </div>
            {form.formState.errors.root && (
              <p className="text-sm text-red-700" role="alert">
                {form.formState.errors.root.message}
              </p>
            )}
            <Button className="w-full" disabled={login.isPending} type="submit">
              {login.isPending ? 'Logging in…' : 'Log in'}
            </Button>
          </form>
          <p className="mt-5 text-sm text-slate-700">
            New to Kodnavis?{' '}
            <Link className="font-medium underline" to="/signup">
              Create an account
            </Link>
          </p>
        </CardContent>
      </Card>
    </main>
  );
}

function readRedirect(state: unknown, queryRedirect: string | null): unknown {
  if (typeof state === 'object' && state !== null && 'from' in state) {
    return state.from;
  }
  return queryRedirect;
}

function readSuccessMessage(state: unknown): string | null {
  if (typeof state !== 'object' || state === null || !('success' in state)) return null;
  return typeof state.success === 'string' ? state.success : null;
}
