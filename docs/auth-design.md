# Milestone 1 authentication design

## Accounts and passwords

- Normalize email by trimming surrounding whitespace and lowercasing it before lookup or storage. Enforce uniqueness with a database unique index on `lower(email)`.
- Store Argon2id encoded hashes, including algorithm version, salt, and parameters. Initial parameters: 64 MiB memory, 3 iterations, parallelism 1, 16-byte salt, and 32-byte output.
- Accept passwords from 12 to 128 UTF-8 bytes. Do not trim passwords. On successful login, rehash when the encoded hash uses older parameters.
- For unknown or inactive accounts, verify the supplied password against a fixed dummy Argon2id hash so login paths have similar work. Bound concurrent hashes with a semaphore. Wait briefly for a slot; if still saturated, return 429 for a caller-specific limit or 503 for global saturation, with `Retry-After`. Apply the same behavior to dummy-hash verification.

## Sessions and cookies

- Generate opaque 256-bit random session tokens. Send them only in an HttpOnly cookie; store only their SHA-256 hashes with a unique constraint. Enforce expiration on every authenticated request.
- Use a fixed 30-day expiry. Login rotates the presented session and creates a new one; logout revokes the server-side session and clears the cookie. Signup does not automatically log in.
- Periodically delete expired sessions. Session lifetime and revocation policy for administrators are deferred; this milestone uses the same expiry for all roles.
- Cookie settings: `HttpOnly`, `SameSite=Lax`, `Path=/`, no `Domain`, and `Max-Age` matching expiry. `Secure=false` only for local HTTP development; production uses `Secure=true`.

## CSRF and origins

- Validate `APP_ORIGIN` as one absolute origin at startup. For every unsafe HTTP method, require an exact `Origin` match; reject missing or mismatched origins. Do not enable CORS.
- Derive the synchronizer token as HMAC-SHA-256 of the session ID using `CSRF_SECRET`, a configured secret of at least 32 bytes validated at startup. Require the token in `X-CSRF-Token` for authenticated unsafe requests. Signup and login have no session yet, so their unsafe requests rely on the same strict Origin check.
- The Vite dev proxy preserves the browser's `Origin`. For local development set `APP_ORIGIN=http://localhost:5173` (or the exact origin used to open Vite); the backend must compare against that browser origin, not its internal Compose address.

## Rate limits and request limits

- Signup: rate limit to 10 attempts per client IP per hour. An existing normalized email returns 409; this response is rate-limited.
- Login: enforce a limit of 30 attempts per IP per minute, 5 attempts per `(IP, normalized email)` pair per 15 minutes, and a generous per-email shaping limit. After 20 attempts per email in one minute, add 250 ms per attempt, capped at 2 seconds. This limit slows rather than blocks, reducing the ability to lock out a victim by targeting their address. Use the socket peer address unless trusted proxies are explicitly configured.
- Keep limiter state in memory for the single-instance milestone. Bound the map to 16,384 buckets; when full, evict the least-recently-used entry before admitting a new key. Return `Retry-After` for hard limits.
- Limit JSON request bodies to 1 MiB and reject oversized requests.
- Hash concurrency saturation waits briefly, then returns 429 or 503 with `Retry-After` as described above.

## Authorization, endpoints, and seeding

- Authentication middleware loads the session and checks `is_active` on every request. Deactivating a user revokes all of their sessions in the same transaction.
- Middleware provides early role rejection; services repeat authorization checks for protected business operations.
- `GET /api/auth/me` returns the authenticated user and the derived CSRF token. Anonymous requests receive the standard 401 JSON error. Signup and login return the session cookie; logout revokes the session and requires CSRF.
- Provide an explicit one-time admin seed CLI command. Accept email as an argument or environment variable; accept password from a prompt/stdin or environment variable. Hash with the same Argon2id parameters and refuse to overwrite an existing account.

## Logging and signup enumeration

- Emit structured auth-event logs for login success/failure, signup result, logout, session revocation, and admin seeding. Include request ID and event type; never log passwords, tokens, CSRF values, cookies, or full email addresses.
- This milestone intentionally returns 409 for an already-registered email during signup, which can reveal account existence. Rate limiting reduces probing. Generic signup responses require email delivery and are deferred to Milestone 7, when verification/reset email flows are implemented.
