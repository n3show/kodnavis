# Kodnavis

Programming education platform. This repository is being built milestone by milestone; see [SPEC.md](SPEC.md) for scope and architecture.

## Local development (Windows)

1. Install Docker Desktop with the WSL2 backend, Go, and [go-task](https://taskfile.dev/).
2. Copy `.env.example` to `.env` and update credentials for your machine.
3. Start local infrastructure from PowerShell: `docker compose up -d postgres minio`.
4. Start the API: `task backend:run`.
5. Check liveness at `http://localhost:8080/api/health`; readiness at `http://localhost:8080/api/ready` checks PostgreSQL.

MinIO API is at `http://localhost:9000` and its console is at `http://localhost:9001`. Local development credentials are in `.env.example`.

Run migrations with `task migrate:up` and generate database code with `task sqlc`. Part A provides the backend and local services; frontend and CI setup are added in Part B.

Run the real-PostgreSQL handler and store integration checks with `task backend:integration` after starting PostgreSQL. The task supplies the local default `TEST_DATABASE_URL`; set that variable to use another database.
