import { zodResolver } from '@hookform/resolvers/zod';
import { useMutation } from '@tanstack/react-query';
import { useForm } from 'react-hook-form';
import { Link, useNavigate, useSearchParams } from 'react-router-dom';
import { Button } from '@/components/ui/button';
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { api } from '@/lib/api/client';
import { authErrorMessage, getSafeInAppPath } from './auth-state';
import { credentialsSchema, type CredentialsForm } from './auth-schema';

export function SignupPage() {
  const navigate = useNavigate();
  const [searchParams] = useSearchParams();
  const form = useForm<CredentialsForm>({ resolver: zodResolver(credentialsSchema) });
  const signup = useMutation({
    mutationFn: api.signup,
    onSuccess: () => {
      const redirect = getSafeInAppPath(searchParams.get('redirect'));
      const query = redirect === '/' ? '' : `?redirect=${encodeURIComponent(redirect)}`;
      navigate(`/login${query}`, {
        replace: true,
        state: { success: 'Your account is ready. Log in to continue.' },
      });
    },
    onError: (error) => {
      form.setError('root', { message: authErrorMessage(error, 'signup') });
    },
  });

  return (
    <main className="mx-auto max-w-md px-6 py-12">
      <Card>
        <CardHeader>
          <CardTitle>Create your account</CardTitle>
          <CardDescription>Sign up to start learning with Kodnavis.</CardDescription>
        </CardHeader>
        <CardContent>
          <form
            className="space-y-5"
            noValidate
            onSubmit={form.handleSubmit((credentials) => signup.mutate(credentials))}
          >
            <div className="space-y-2">
              <Label htmlFor="signup-email">Email</Label>
              <Input
                autoComplete="email"
                id="signup-email"
                type="email"
                {...form.register('email')}
                aria-invalid={Boolean(form.formState.errors.email)}
                aria-describedby={form.formState.errors.email ? 'signup-email-error' : undefined}
              />
              {form.formState.errors.email && (
                <p className="text-sm text-red-700" id="signup-email-error" role="alert">
                  {form.formState.errors.email.message}
                </p>
              )}
            </div>
            <div className="space-y-2">
              <Label htmlFor="signup-password">Password</Label>
              <Input
                autoComplete="new-password"
                id="signup-password"
                type="password"
                {...form.register('password')}
                aria-invalid={Boolean(form.formState.errors.password)}
                aria-describedby={
                  form.formState.errors.password ? 'signup-password-error' : 'password-help'
                }
              />
              <p className="text-sm text-slate-600" id="password-help">
                Use 12 to 128 UTF-8 bytes.
              </p>
              {form.formState.errors.password && (
                <p className="text-sm text-red-700" id="signup-password-error" role="alert">
                  {form.formState.errors.password.message}
                </p>
              )}
            </div>
            {form.formState.errors.root && (
              <p className="text-sm text-red-700" role="alert">
                {form.formState.errors.root.message}
              </p>
            )}
            <Button className="w-full" disabled={signup.isPending} type="submit">
              {signup.isPending ? 'Creating account…' : 'Create account'}
            </Button>
          </form>
          <p className="mt-5 text-sm text-slate-700">
            Already registered?{' '}
            <Link className="font-medium underline" to="/login">
              Log in
            </Link>
          </p>
        </CardContent>
      </Card>
    </main>
  );
}
