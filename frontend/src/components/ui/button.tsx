import type { ButtonHTMLAttributes } from 'react';
import { cn } from '@/lib/utils';

type ButtonProps = ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'default' | 'outline' };

export function Button({ className, variant = 'default', ...props }: ButtonProps) {
  return (
    <button
      className={cn(
        'inline-flex min-h-10 items-center justify-center rounded-lg px-4 font-medium transition focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 disabled:opacity-50',
        variant === 'default'
          ? 'bg-slate-900 text-white hover:bg-slate-700'
          : 'border border-slate-300 bg-white text-slate-800 hover:bg-slate-50',
        className,
      )}
      {...props}
    />
  );
}
