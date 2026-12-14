# Kodnavis

Programming education platform. This repository is being built milestone by milestone; see [SPEC.md](SPEC.md) for scope and architecture.

## Local development (Windows)

1. Install Docker Desktop with the WSL2 backend, Go 1.23.2, [go-task](https://taskfile.dev/), and Node.js 22.12.0 with npm 10.9.0.
2. Copy `.env.example` to `.env` and update credentials for your machine. Task loads this file
   automatically; its `DATABASE_URL` uses `localhost` for commands and services run on the host.
3. Install locked frontend dependencies from PowerShell: `cd frontend; npm.cmd ci; cd ..`.
4. Choose one backend mode. For the full Docker stack, run `docker compose up --build`; do not also
   run `task backend:run`, because both backends bind port 8080. For host development, start only
   PostgreSQL with `docker compose up -d postgres`, then run `task backend:run` and
   `task frontend:dev` in separate terminals. Compose sets the backend container's `DATABASE_URL`
   to the `postgres` service hostname; host-run tasks use `localhost` from `.env`.
5. Open the frontend at `http://localhost:5173`. The Vite dev server proxies `/api` to the backend at `http://localhost:8080`.
6. Check liveness at `http://localhost:8080/api/health`; readiness at `http://localhost:8080/api/ready` checks PostgreSQL.

Apply migrations with `task migrate:up` before signup, login, or admin seeding; use
`task migrate:down` to roll back. These host tasks also read `DATABASE_URL` from `.env`.
Generate database code with `task sqlc`. Expired sessions are cleaned every hour by default; set
`SESSION_CLEANUP_INTERVAL` to another Go duration such as `30m` to change the interval. Generate
frontend API types from `api/openapi.yaml` with `task api:gen`; `task api:check` verifies committed
types match the contract.

Run the real-PostgreSQL handler and store integration checks with `task backend:integration` after starting PostgreSQL. The task supplies the local default `TEST_DATABASE_URL`; set that variable to use another database. CI runs backend race tests and vet, plus frontend lint, typecheck, tests, build, and generated API type consistency checks on pushes to `main`/`master` and pull requests.

After applying migrations, set `ADMIN_EMAIL` and optionally `ADMIN_PASSWORD`, then run
`task auth:seed-admin` from PowerShell. If `ADMIN_PASSWORD` is unset, the command reads it from
the terminal without echo. For non-interactive use, redirect stdin from a protected file instead
of putting the password in the command line. Set `CSRF_SECRET` to a random secret of at least 32
bytes and set `COOKIE_SECURE=true` outside local HTTP development.

Open `http://localhost:5173/signup` to create a student account, then use
`http://localhost:5173/login` to sign in. To sign in as an administrator locally, set `ADMIN_EMAIL`
and `ADMIN_PASSWORD` (or use the no-echo password prompt), run `task auth:seed-admin`, then log in
with those credentials. The `/admin` route is available only to the seeded administrator; a
student account receives an access denied message.
