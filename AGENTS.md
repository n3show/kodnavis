# AGENTS.md

Instructions for any AI agent working in this repository. Read `SPEC.md` first; it is the source of truth.

## Environment

- Developer machine is **Windows**. Docker Desktop (WSL2) is used for Postgres and containers.
- Commands must work in PowerShell. Do not assume bash, `make`, or Linux-only tools. Use `Taskfile.yml` (go-task) for shared commands.
- Line endings are enforced by `.gitattributes` (LF in the repo).

## Commands

Prefer the Taskfile targets; they wrap the raw commands.

| Task                             | Command                                                               |
| -------------------------------- | --------------------------------------------------------------------- |
| Start infra (postgres)           | `docker compose up -d postgres`                                       |
| Start everything                 | `docker compose up --build`                                           |
| Run migrations up / down         | `task migrate:up` / `task migrate:down`                               |
| Generate sqlc code               | `task sqlc`                                                           |
| Generate API types from OpenAPI  | `task api:gen`                                                        |
| Backend run                      | `task backend:run`                                                    |
| Backend test                     | `task backend:test` (`go test ./... -race`)                           |
| Backend lint                     | `task backend:lint` (`golangci-lint run`)                             |
| Frontend dev                     | `task frontend:dev`                                                   |
| Frontend test / lint / typecheck | `task frontend:test`, `task frontend:lint`, `task frontend:typecheck` |
| Everything CI runs               | `task ci`                                                             |

If a task does not exist yet, create it in `Taskfile.yml` rather than documenting a raw command.

## General rules

- Do exactly the task you were given. No unrequested features, refactors, or dependency changes.
- Follow the milestone order in `SPEC.md`. Do not start a later milestone.
- Before saying a task is done: build, lint, typecheck, and run tests. Report what you actually ran and the result. Do not claim success without running things.
- Never commit secrets or `.env`. Add new config keys to `.env.example` and to config validation.
- Ask before: changing the stack, adding a significant dependency, changing the data model in a way that affects existing migrations, or deleting files you did not create.
- Never edit an already-merged migration; add a new one.
- Commit in small steps with Conventional Commit messages.
- If requirements are ambiguous or conflict with `SPEC.md`, stop and ask instead of guessing.

## Backend (Go) conventions

- Layering: `handler -> service -> store`. No SQL outside `store`. No HTTP types in `service`.
- Constructor injection; no package-level mutable state.
- Always handle errors; wrap with `fmt.Errorf("...: %w", err)`; use sentinel or typed errors mapped to HTTP status in one place.
- Pass `context.Context` as the first parameter; respect cancellation and timeouts.
- SQL via sqlc only, parameterized. Write queries in `backend/queries/`, never hand-edit generated code.
- Migrations via goose in `backend/migrations/`, each with `Up` and `Down`.
- Logging with `log/slog`, structured, with request ID. Never log passwords, tokens, or full cookies.
- Validate all input at the handler boundary. Authorization is enforced in the service layer too.
- Tests: table-driven unit tests for services; integration tests hit a real Postgres, not mocks of the DB.
- Keep `gofmt`, `go vet`, and `golangci-lint` clean.
- Maximum line length is 100 characters (enforced by the `lll` linter). `gofmt` does not wrap lines, so wrap them yourself: put each field of a struct literal and each argument of a long call on its own line, with a trailing comma and the closing brace on its own line.
- Extract small helpers (for example `toPgUUID`, `toPgText`) instead of repeating `pgtype` conversions inline.
- In sqlc queries, name every parameter (`sqlc.arg(ip)`), so generated code has meaningful field names instead of `Column4`.

## Frontend conventions

- TypeScript `strict`; no `any` without a comment explaining why.
- API types come from the generated OpenAPI types; do not hand-write duplicate types. All requests go through one API client module.
- Server state with TanStack Query; forms with react-hook-form + zod.
- UI with shadcn/ui components and Tailwind. Add components via the shadcn CLI. No large custom CSS.
- Feature-based folders under `src/features/`; shared pieces in `src/components/` and `src/lib/`.
- Format with Prettier (print width 100) and keep it enforced in lint and CI.
- Every form and interactive element must be accessible (labels, focus states, keyboard use).
- Render user or admin Markdown through a sanitizing pipeline.

## Docker conventions

- Multi-stage builds, pinned image versions, non-root runtime user, healthchecks.
- Compose files: `docker-compose.yml` for dev; a separate production-oriented file when milestone 7 is reached.
- Persistent data in named volumes. No credentials baked into images.

## Workflow (applies to every task)

1. Create the branch yourself. Start from an up-to-date `main` with a clean working tree (`git checkout main`, `git pull`, `git status`), then `git checkout -b feat/<short-name>` (or `fix/`, `chore/`). If the tree is not clean or the pull fails, stop and ask. Never commit directly to `main`. Pushing and opening the pull request are done by the human unless told otherwise.
2. Before writing code, post a short plan and wait for approval. Skip the wait only for trivial changes.
3. If a milestone or task is large, split it into parts that each produce a reviewable diff (roughly under 500 changed lines, excluding generated code). Stop after each part and report.
4. After finishing, run the checks and report: what changed, what was run with results, decisions not covered by SPEC.md, and open questions.
5. Wait for review feedback. Fix Critical and Important findings, then report again.

## Roles

### Coder

Implement one task at a time. Write tests with the code. Run the full check (`task ci` or the relevant subset) and fix failures before reporting. Summarize: what changed, what was run, any decisions or deviations, and any open questions.

### Reviewer (read-only)

Never modify files. Review `git diff main...HEAD` against `SPEC.md` and this file. Check:

1. Correctness and edge cases
2. Security (authN/authZ, injection, CSRF, XSS, secrets, rate limiting)
3. Data integrity (transactions, constraints, migrations up/down, indexes)
4. Test quality and coverage of the new behavior
5. Architecture and layering violations
6. Scope creep (anything not requested)
7. Docker, config, and Windows compatibility

Output findings grouped as **Critical / Important / Minor**, each with file and line, the problem, and a concrete fix. End with a verdict: `APPROVE`, `APPROVE WITH CHANGES`, or `REQUEST CHANGES`.
