# WP-4 (storage slice): MinIO file storage for class materials — design and plan

**Date:** 2026-12-08
**Status:** built 2026-12-08 (uncommitted), approved the same day with all answers as recommended (D-011)
**WP:** WP-4, storage slice only (`/Users/Project/IAII/docs/roadmap.md`),
pulled ahead by D-010. Redis, Asynq and the scheduler keep their place.
**Sources:**
- PRD pages: p.5 (Material entity: download only), p.7 (material fields:
  25 MB per file, 500 MB per class), p.13 (file storage: "MinIO,
  accessed over the S3 protocol", for class materials and task images),
  p.34 (upload errors name the limit)
- Design prototypes: none. Nothing visible changes.
- Decisions: D-010 (this slice first), D-009 (the editor follows and
  reuses this storage), Critical Rule 1 of the repo (two env files only)

## Starting point (checked 2026-12-08)

- Materials are stored in `class_materials.content` (`bytea`), read whole
  into memory on upload and download (`service/material.go`,
  `repository/material.go`).
- The table was added by the **uncommitted** revision `5d2c7a91e4b3`. It
  has never been committed or released, and the dev database holds **0
  rows**. So no file needs copying out of Postgres: the migration only
  changes the column.

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| STORAGE (p.13) | Files live in MinIO, reached over S3 | MinIO in `docker-compose.yml` and `docker-compose.prod.yml`. The Go API talks to it through a small `storage.Store` interface (S3 protocol) | D-010 |
| MAT-FIELDS | 25 MB per file, 500 MB per class, numbered suffix on a name clash | Unchanged. The checks stay in the same Postgres transaction. The object is written to MinIO **before** the row is committed, and removed again if the row fails | — |
| T-10, T-11 | Upload, download, delete; download only, no indexing | Same routes and answers as today. Download streams from MinIO through the API, so the session check stays where it is and MinIO is never exposed to the browser | — |
| Delete rules | Deleting a file, task or class removes its content | Deleting a material or a class also deletes the objects, after the database commit. A failed object delete is logged, not shown to the user (the row is already gone) | — |

**Out of scope here:** task images and the editor (next plan, D-009);
Redis, Asynq, the scheduler and the orphan sweep job (the rest of WP-4);
presigned URLs (not needed while files stream through the API).

## Decisions needed from the user

**S-1. MinIO's credentials, given the two-env-file rule.** The MinIO
container needs `MINIO_ROOT_USER` / `MINIO_ROOT_PASSWORD`, and Compose
cannot read `.env.be` to fill in another service's `environment:`.
- **A (recommended):** the `minio` service also loads `.env.be`. The keys
  are named `MINIO_ROOT_USER` / `MINIO_ROOT_PASSWORD` there, and the Go
  API uses the same pair. No third env file. Cost: the MinIO container
  can also see the other backend settings (DB password, LLM keys), and
  the API uses MinIO's root user rather than a narrower key.
- **B:** a third file `.env.minio` used only by MinIO, and a separate key
  for the API. Cleaner separation, but it breaks Critical Rule 1, which
  needs your explicit decision.
- **C:** dev keeps the keys written in `docker-compose.yml`, and prod
  points at an external S3 service instead of a bundled MinIO. This goes
  against D-010 ("MinIO in the dev and prod compose files").

**S-2. Go library for S3.**
- **A (recommended):** `github.com/minio/minio-go/v7` (Apache-2.0): small,
  made for MinIO, works with any S3 service.
- **B:** `aws-sdk-go-v2`: the AWS standard, but heavier.

## Data

New Alembic revision after `5d2c7a91e4b3`:
- `class_materials`: add `object_key VARCHAR(255) NOT NULL`, and add
  `content_type VARCHAR(100) NOT NULL`. Drop `content`.
- The revision **refuses to run** if `class_materials` has any row. The
  table was never released, so this should never trigger. It stops a
  silent loss of data if a database somehow has rows.
- Downgrade: put back `content BYTEA NULL`, drop `object_key` and
  `content_type`.
- Object keys: `materials/<class_id>/<material_id>`. The bucket is
  `ailearning` (setting `S3_BUCKET`).

## Rules

- **Upload:** check type and size as today. Then stream the body to MinIO
  under a new key, and save the row in the class-locked transaction
  (500 MB cap, name suffix). If the row fails (cap reached, class gone),
  delete the object and return today's error. Request size stays bounded
  by `MaxMaterialSize`, so the whole body is never held in memory.
- **Download:** read the row (permissions as today), then stream the
  object with `Content-Type`, `Content-Length` and
  `Content-Disposition: attachment; filename*=…`. If the object is
  missing: 404 "Material not found." and an error in the log.
- **Delete material:** delete the row, then the object.
- **Delete class:** collect the class's object keys, delete the class (the
  database cascades), then delete the objects.
- **Startup:** the API checks that the bucket exists and creates it if
  missing. If MinIO cannot be reached, startup fails with a clear log
  line, the same way a missing database fails.
- `GET /health/ready` also checks storage (bucket reachable). `/health/live` stays process-only.

## API

No route or response changes. Today these routes are for the Admin only;
the teacher and student routes come with WP-8 and use the same store.
```
GET    /admin/classes/:class_id/materials       admin → list (unchanged)
POST   /admin/classes/:class_id/materials       admin, multipart → 201 row
GET    /admin/materials/:material_id/download   admin → file stream
DELETE /admin/materials/:material_id            admin → 204
```

Settings (`.env.be.example`, Go `utils/config.go`): `S3_ENDPOINT`
(`minio:9000`), `S3_BUCKET`, `S3_USE_SSL`, `S3_REGION`, and credentials
per S-1.

Compose:
- **dev:** service `minio` with a pinned `minio/minio` release tag, volume
  `miniodata`, a healthcheck, and the console on `127.0.0.1:9001` only.
  `api` depends on `minio: service_healthy`.
- **prod:** the same service with no host ports and its own volume. `api`
  depends on it.

## Frontend

No change. The download already goes through the API as a blob.

## Tests

- **Go unit:** a `storage.Memory` fake behind the same interface.
  - Upload writes an object, and the object is removed when the row fails
    (class full, class gone).
  - Download streams the bytes and headers.
  - Deleting a material or a class removes its objects.
  - A missing object gives 404.
  - Run with the race detector.
- **Go integration:** `storage/minio_test.go` against a real MinIO,
  skipped unless `S3_TEST_ENDPOINT` is set. CI gets a `minio` service
  container in `test-integration.yml`.
- **Schema (pytest):** upgrade and downgrade, and the revision refuses to
  run when a row exists.
- **Frontend:** unchanged suite stays green.
- **E2E (Playwright):** upload PDF and TXT, download one (compare the
  bytes), delete it, then check the object is gone from MinIO with
  `mc ls`.
  - Temporary accounts: one admin. I ask before the run.
  - Evidence: `evidence/2026-12-08-file-storage/`.

## Order of work

1. Revision and model change (`object_key`, `content_type`). Schema
   tests.
2. Package `storage` (interface, MinIO and memory implementations),
   config, bucket check at startup, health.
3. Material service and repository on the store. Class delete cleans up
   objects. Unit tests.
4. Compose (dev, prod), `.env.be.example`, CI service container.
5. Full check (Go vet/test/race, schema, frontend), Docker smoke test,
   E2E.

## Changes found while building (2026-12-08)

- **The MinIO image.** The plan said "a pinned `minio/minio` release
  tag". The MinIO project no longer publishes images: `minio/minio`
  (Docker Hub), `quay.io/minio/minio` and `bitnami/minio` all fail to
  resolve. The only published build found is Chainguard's
  `cgr.dev/chainguard/minio` (MinIO `RELEASE.2026-12-07T00-10-36Z`,
  AGPLv3 like every MinIO build). Its free tier offers only `latest`, so
  the compose files and CI pin it **by digest**. To update it, pull the
  new `latest`, read its version (`--version`), and change the digest in
  all three places.
- **Healthcheck.** The image has no curl or wget, so the check is
  `mc ready local`.
- **CI.** A `services:` container cannot be given `server /data` (the
  image has no default command), so the new job
  `test-storage-integration` starts MinIO with `docker run`.
- **Ruff.** `ruff format --check` over `src/backend` reports 36 old files
  and `ruff check` one old import order (`1195ce546d23`). They predate
  this work. The new files pass.

## Docs to update

- Repo: root `CLAUDE.md` and `README.md` (MinIO service, settings,
  console port), the Go `CLAUDE.md` and `README.md` (storage package),
  the `docker-smoke-test` / `full-stack-dev` skills (one more service).
- Workspace: `docs/status.md` (storage rows), `docs/roadmap.md` (WP-4
  storage slice), `docs/schedule.md` D8, `docs/worklog.md`.
