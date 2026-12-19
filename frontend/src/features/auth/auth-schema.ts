import { z } from 'zod';

const passwordSchema = z.string().superRefine((password, context) => {
  const byteLength = new TextEncoder().encode(password).length;
  if (byteLength < 12 || byteLength > 128) {
    context.addIssue({
      code: z.ZodIssueCode.custom,
      message: 'Password must be between 12 and 128 UTF-8 bytes.',
    });
  }
});

export const credentialsSchema = z.object({
  email: z.string().trim().toLowerCase().email('Enter a valid email address.').max(254),
  password: passwordSchema,
});

export type CredentialsForm = z.infer<typeof credentialsSchema>;
