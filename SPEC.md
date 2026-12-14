# SPEC: Programming Education Platform

Source of truth for what we are building. If code and this document disagree, raise it; do not silently pick one.

## 1. Goal

A web platform where people learn programming through structured courses made of text lessons, video, and quizzes, with progress tracking. Content is managed by admins through a built-in admin panel.

Roles:

- **Visitor:** browses published courses and free previews.
- **Student:** registered user; takes courses, submits quizzes, tracks progress.
- **Admin:** manages all content and users via `/admin`.

## 2. Tech stack (fixed; changing it requires an explicit decision)

| Area           | Choice                                                                                                                                                                                                       |
| -------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Backend        | Go (latest stable), `chi` router, `pgx/v5`, `sqlc` for typed queries, `goose` for migrations, `log/slog` for logging                                                                                         |
| Database       | PostgreSQL 16                                                                                                                                                                                                |
| Frontend       | React 18+, TypeScript (strict), Vite, Tailwind CSS, **shadcn/ui**, React Router, TanStack Query, react-hook-form + zod                                                                                       |
| API contract   | OpenAPI 3 spec at `api/openapi.yaml`; frontend types generated from it (`openapi-typescript`)                                                                                                                |
| Auth           | Email + password (argon2id), server-side sessions stored in Postgres, HTTP-only `Secure` `SameSite=Lax` cookie, CSRF protection for state-changing requests                                                  |
| Video          | See section 5                                                                                                                                                                                                |
| Object storage | Not needed until Video phase 2. Will use the S3 API with presigned URLs; the provider is chosen at that point. **MinIO is not an option** (its community images were withdrawn and the edition is archived). |
| Infra          | Docker + Docker Compose for local dev and production images                                                                                                                                                  |
| CI             | GitHub Actions                                                                                                                                                                                               |
| Dev OS         | Windows (Docker Desktop with WSL2). Tooling must work from PowerShell.                                                                                                                                       |

## 3. Architecture

Monorepo, modular monolith. One Go service, one React SPA, one Postgres.

```
/
  api/openapi.yaml
  backend/
    cmd/server/            # entrypoint, wiring, graceful shutdown
    internal/
      config/              # env-based config, validated at startup
      http/                # router, middleware, handlers (thin)
      service/             # business logic (no HTTP, no SQL)
      store/               # sqlc-generated code + repositories
      auth/                # hashing, sessions, RBAC
      storage/             # S3 client, presigned URLs
    migrations/            # goose SQL migrations
    queries/               # sqlc .sql files
  frontend/
    src/{app,features,components,lib}/
  docker/                  # Dockerfiles, compose files
  .github/workflows/
  Taskfile.yml             # cross-platform task runner (go-task)
```

Layering: `handler -> service -> store`. Handlers parse and validate input and map errors to HTTP. Services hold business rules. Only `store` touches SQL. Dependencies are passed explicitly (constructor injection); no globals.

## 4. Features

### 4.1 Public / student

- Course catalog with search and filtering by level and topic.
- Course page: description, lesson outline, progress.
- Lesson page: Markdown content (syntax-highlighted code blocks), optional video, optional quiz, previous/next navigation.
- Quizzes: multiple-choice (single and multi-answer); server-side grading; explanations shown after submission; attempts stored.
- Progress: mark lessons complete; course progress bar; "continue where you left off".
- Accounts: sign up, log in, log out, password change, email verification and password reset (design now, implement in a later milestone).

### 4.2 Admin panel (`/admin`, role-gated on both frontend and backend)

- CRUD for courses, modules/sections, lessons, quiz questions.
- Draft / published status; reorder lessons and sections (drag and drop).
- Markdown editor with live preview.
- Attach video to a lesson (section 5).
- User list with role management and deactivation.
- Basic stats (users, enrollments, completion rates).
- Audit log of admin write actions.

## 5. Video

Phased, to avoid building a video pipeline too early.

- **Phase 1 (MVP):** a lesson stores a video reference: `provider` (`youtube` | `vimeo` | `url`) and `video_ref`. The frontend renders the right embed or `<video>` player. Admin enters the link in the lesson form.
- **Phase 2:** direct upload from the admin panel to S3-compatible storage via **presigned URLs** (the backend never proxies the file). Store object key, duration, size, status. Playback via signed URLs.
- **Phase 3 (only if needed):** transcoding to HLS (adaptive bitrate) via a background worker or a managed service (Mux / Bunny Stream).

Do not build phases 2 and 3 until asked.

## 6. Data model (initial; evolve via migrations)

- `users` (id uuid, email unique, password_hash, role, is_active, created_at)
- `sessions` (id, user_id, expires_at, created_at, ip, user_agent)
- `courses` (id, slug unique, title, description, level, status, cover_image_key, created_at, updated_at)
- `sections` (id, course_id, title, position)
- `lessons` (id, section_id, slug, title, content_markdown, video_provider, video_ref, position, status, is_free_preview)
- `quiz_questions` (id, lesson_id, type, prompt, explanation, position)
- `quiz_options` (id, question_id, text, is_correct, position)
- `quiz_attempts` (id, user_id, lesson_id, score, answers_json, created_at)
- `lesson_progress` (user_id, lesson_id, completed_at) with composite primary key
- `audit_log` (id, actor_id, action, entity, entity_id, diff_json, created_at)

Conventions: UUID primary keys, `timestamptz` everywhere, foreign keys with explicit `ON DELETE` behavior, indexes for every foreign key and common filter, reversible migrations.

## 7. Non-functional requirements

- **Security (OWASP aware):** parameterized queries only; argon2id; login and signup rate limiting; secure cookie flags; CSRF protection; strict input validation; authorization checks in services, not only in middleware; sanitize rendered Markdown; security headers; no secrets in the repo.
- **Config:** 12-factor, environment variables only; app fails fast on invalid config. Provide `.env.example`.
- **Observability:** structured JSON logs with request ID; `/api/health` (liveness) and `/api/ready` (checks DB).
- **Reliability:** graceful shutdown, DB connection pool settings, request timeouts, consistent JSON error format `{"error": {"code": "...", "message": "..."}}`.
- **Testing:** unit tests for services; integration tests for handlers and store against a real Postgres (testcontainers or the compose DB); frontend component tests (Vitest + Testing Library); a few Playwright end-to-end flows once the UI stabilizes.
- **Accessibility:** WCAG AA basics, keyboard navigation, labelled forms.
- **Performance:** pagination on all list endpoints; no N+1 queries.
- **Docker:** multi-stage builds, small final images, non-root user, healthchecks, pinned base image versions.

## 8. Milestones (build in order, one at a time)

Rule: every milestone ships the UI needed to use its features, built in the last slice after the backend is reviewed. A milestone is done only when a person can use its features in the browser, not just through the API.

0. **Foundation:** repo layout, `docker-compose` (postgres, backend, frontend), Taskfile, goose + sqlc wired, config, logging, health/ready endpoints, OpenAPI skeleton with generated frontend types, Vite + Tailwind + shadcn/ui, CI (lint, test, build), `.gitattributes`, `.env.example`, README with setup steps for Windows.

1. **Auth and roles:** signup/login/logout, sessions, CSRF, RBAC middleware, rate limiting, seed first admin via env/CLI command, and a minimal auth UI (signup, login, logout, current user shown in the header, protected `/admin` route that rejects non-admins). Built in slices: backend first, UI in the last slice.
2. **Content model + admin CRUD:** courses, sections, lessons (Markdown), publish status, reorder, audit log.
3. **Public catalog and lesson pages:** list, search, course page, lesson rendering.
4. **Quizzes:** admin editing, student taking, server-side grading, attempts.
5. **Progress tracking.**
6. **Video phase 1** (embed/URL). Phase 2 only on request.
7. **Hardening and polish:** email verification, password reset, dark mode, error and loading states, a11y pass, e2e tests, production compose file and deployment docs.

## 9. Definition of done (every task)

- Builds, lints, and all tests pass locally and in CI.
- New behavior has tests; bug fixes have a regression test.
- OpenAPI spec updated if the API changed; generated types regenerated.
- Migrations included and tested up and down.
- Docs updated if setup or behavior changed.
- Small, focused commits using Conventional Commits (`feat:`, `fix:`, `chore:`...).
