# WP-16: Security updates (image and dependency vulnerabilities) — design and plan

**Date:** 2026-12-18
**Status:** approved 2026-12-21; built on `fix/security-updates` (see "As built")
**WP:** WP-16 (`/Users/Project/IAII/docs/roadmap.md`)
**Sources:**
- PRD pages: p.33 (non-functional requirements: access control, secrets);
  p.9–10 (architecture)
- Design prototypes: none (no screen changes)
- Decisions: D-039 (Q-1..Q-4 below, all A, 2026-12-18); D-033 (WP-15 removes the
  `-migrate` image)
- Scan: `/Users/Project/IAII/evidence/2026-12-18-image-scan/` (Trivy
  0.77.0, `main` `ef59efc` = v3.6.0, `summary.txt`)

## Why

A Trivy scan of the v3.6.0 images (asked by the user on 2026-12-18) found:

| Image | CRITICAL | HIGH | What matters |
|---|---|---|---|
| frontend | 3 | 18 | `next` 16.3.4: GHSA-2464-fhr4-w9xw, unauthenticated remote code execution in the Image Optimization API (`/_next/image`). The app imports no `next/image`, but the endpoint is served by default and `proxy.ts` excludes `_next/image` from the route guard, so anyone can reach it. GHSA-673q-mjm6-r5xr (`use cache`) and GHSA-vcvr-r3jv-pc5j (`next/og`) are in code the app does not use. All fixed in 16.4.1. Also `next` CVE-2026-94482 (DoS) and CVE-2026-94483 (SSRF in Image Optimization), `sharp` 0.35.4 (librsvg), and Alpine 3.22.5 packages (musl, zlib, openssl, busybox) |
| api-go | 0 | 13 | Alpine 3.22.8 packages (openssl, busybox); `golang.org/x/net` v0.63.0 → v0.64.0; `github.com/klauspost/compress` v1.19.2 → v1.20.2 (indirect) |
| migrate | 2 | 95 | Debian 12 base, 75 HIGH with no fix published; one-shot, not exposed; removed by WP-15 |
| minio (pinned digest) | 0 | 2 | Go stdlib in MinIO, fixed in build `0.20261210.190649-r1` |
| redis (pinned digest) | 0 | 6 | busybox, fixed in a newer `8-alpine` build |

No secrets were found in the app images.

## PRD trace

| PRD ID | PRD says (short) | This plan | Decision |
|---|---|---|---|
| NFR (access control) | Role checks on every API call | An unauthenticated RCE in the frontend container bypasses every role check; closing it keeps the rule meaningful | — |
| NFR (secrets) | Provider keys encrypted, never returned | The frontend container holds no keys, but an RCE there could reach the internal network; closing it protects the rule | — |
| ARCH-* | Go API, Next.js frontend, Redis, MinIO | Same services, newer patch versions; no behaviour change | — |

No user-facing behaviour changes. Every route, response and screen stays
as it is.

**Out of scope here:**
- Removing the `-migrate` image and Python: WP-15.
- Medium and low findings with no fix, and findings in images used only
  in dev or CI (`postgres:15-alpine`, `searxng`): noted, not changed,
  except the Postgres tag note below.

## Decisions needed from the user

- **Q-1. Turn off the image optimizer?** The app uses no `next/image`.
  - **A (recommended):** `images: { unoptimized: true }` in
    `next.config.ts`, so `/_next/image` is not served at all: the
    advisory class (two of the five `next` findings) cannot return in a
    later version. If `next/image` is ever used, images are served as
    they are.
  - B: only upgrade `next`.
- **Q-2. Go runtime base image.**
  - **A (recommended):** `alpine:3.22` → `alpine:3.24` (the line
    `postgres:15-alpine` already uses) plus `apk upgrade --no-cache`, so
    every rebuild takes the latest patches.
  - B: stay on 3.22 and add `apk upgrade --no-cache` only.
- **Q-3. The `-migrate` image, until WP-15 removes it.**
  - **A (recommended):** `apt-get upgrade` in its Dockerfile and upgrade
    `pip`'s `wheel` and `jaraco.context` (20 HIGH fixable, the rest have
    no fix). Cheap, and it ships if WP-15 slips.
  - B: leave it; WP-15 removes it.
- **Q-4. Scan in CI.**
  - **A (recommended):** a Trivy step in `pr-validate.yml` after the
    image builds and in `release.yml` before push: it fails on a
    CRITICAL or HIGH that has a fix, and lists the rest. It runs on the
    images CI already builds; no account or secret needed.
  - B: no CI step; scan by hand before a release.

**Answered 2026-12-18 (D-039): Q-1 = A, Q-2 = A, Q-3 = A, Q-4 = A.**

## Data

None. No migration.

## Changes

### Frontend (`src/frontend`)
- `package.json` / `bun.lock`: `next` 16.3.4 → 16.4.1,
  `eslint-config-next` to the same version, `sharp` → 0.35.5
  (`bun install`; the lockfile is regenerated, not hand-edited).
- `next.config.ts`: `images: { unoptimized: true }` (Q-1 A).
- `Dockerfile`: `apk upgrade --no-cache` in the runner stage (with the
  existing `apk add curl`). The `oven/bun:1.4.2-alpine` tag is moved to
  the newest 1.4.x Alpine tag at build time if one exists (checked when
  building; otherwise kept and patched by `apk upgrade`).
- `proxy.ts` keeps excluding `_next/image` (harmless once the optimizer
  is off).

### API (`src/backend-go`)
- `go get golang.org/x/net@v0.64.0 github.com/klauspost/compress@v1.20.2`,
  `go mod tidy`.
- `Dockerfile`: `FROM alpine:3.24` (Q-2 A), `apk upgrade --no-cache`
  before `apk add`.

### Schema image (`src/backend`, Q-3 A)
- `Dockerfile`: `apt-get update && apt-get upgrade -y` and clean the lists;
  `pip install --upgrade wheel jaraco.context` (or the versions the base
  image's pip pulls in).

### Compose (dev and prod)
- Redis and MinIO digests moved to the current `redis:8-alpine` and
  `cgr.dev/chainguard/minio:latest` digests (looked up when building,
  scanned before pinning). Both compose files change on the same lines
  only (repo `CLAUDE.md` rule 2: the files stay separate).
- `postgres:15-alpine` (dev only, not pinned): no change; `docker pull`
  refreshes it. Noted in the README troubleshooting.

### CI (Q-4 A)
- `pr-validate.yml`: after `test-build-*`, a `scan-images` job (or a step
  in each build job) with `aquasecurity/trivy-action` pinned to a commit
  SHA, `severity: CRITICAL,HIGH`, `ignore-unfixed: true`,
  `exit-code: 1`, scanning the image that job just built.
- `release.yml`: the same step before each image is pushed.
- A `.trivyignore` only if a finding must be accepted, each line with a
  reason and a date (none planned).

## Tests

- **Go:** `gofmt`, `go vet`, `go test -race ./...` (dependency bump).
- **Schema:** `pytest` migration suite in a throwaway Postgres (the image
  base changed).
- **Frontend:** lint, `tsc`, `next build`, `bun test` (Next.js minor
  bump; the build output is `standalone` as before).
- **Images:** rebuild all three; Trivy again: frontend and api-go with 0
  CRITICAL and 0 fixable HIGH; migrate with 0 fixable CRITICAL/HIGH;
  Redis and MinIO at the new digests with 0 fixable HIGH. Results in
  `evidence/<date>-security-updates/`.
- **Stack:** `docker-smoke-test` skill (all services healthy, register
  through the frontend, route guard), and `curl -I /_next/image?...`
  answers 404/400, not an optimized image (Q-1 A).
- **E2E (Playwright):** a short run as each role (admin, teacher,
  student: sign in, open the dashboard, open a class, open a chat page),
  with video and screenshots into `evidence/<date>-security-updates/`.
  No real LLM call. It needs three temporary accounts: asked before the
  run, deleted after (`left_over = 0`).

## Order of work

1. Branch `fix/security-updates` off `main` (v3.6.0).
2. Frontend: `next`, `eslint-config-next`, `sharp`; `images.unoptimized`;
   Dockerfile. Lint, build, tests.
3. Go: the two modules; Dockerfile base. vet, race tests.
4. Schema Dockerfile (Q-3). pytest.
5. Redis and MinIO digests (scan each candidate first).
6. Rebuild and scan all images; save the results.
7. CI scan step (Q-4); check it with `act` or a draft PR run when the
   user asks for the PR.
8. Smoke test and the short E2E.
9. Docs.

Ship as its own PR and release (`fix:` commits → v3.6.1) before WP-15,
so the RCE fix does not wait for the migration work.

## Docs to update

- Repo: root `CLAUDE.md` (CI section: the scan step; required checks list
  in "Known, deliberately deferred gaps"), `src/frontend/CLAUDE.md`
  (image optimizer off and why), `src/backend-go/README.md` (base image),
  root `README.md` (refreshing `postgres:15-alpine`), the `security-check`
  skill (mention the image scan).
- Workspace: `docs/status.md` NFR row (image scan), `docs/roadmap.md`
  WP-16, `docs/schedule.md` (E5/E6), `docs/worklog.md`, and the Claude
  Sheet.

## As built (2026-12-21)

Branch `fix/security-updates` off `main` at v3.7.0 (`ada31c3`; the plan
was written on v3.6.0). Where it differs from the plan above:

- **`next` 16.4.6, not 16.4.1.** On 21 Dec the GitHub advisory database
  lists 7 advisories that affect 16.4.1 and none for 16.4.6 or 16.5.3;
  16.4.6 is the newest patch on the line the plan chose.
  `eslint-config-next` 16.4.6 with it. `sharp` is not a direct
  dependency: `bun install` resolved next's `^0.35.4` to 0.35.6.
- **A new lint rule** in `eslint-config-next` 16.4.6
  (`no-location-assign-relative-destination`) flags the 401 redirect in
  `src/lib/api.ts` and a test sentinel; both disabled on the line with the
  reason (an axios interceptor outside React needs a full load).
- **Bun base** `oven/bun:1.4.2-alpine` → `1.4.5-alpine` (Alpine 3.24).
- **`-migrate`:** besides `apt-get upgrade` and the newest setuptools and
  wheel, **pip is removed** from the image: every pip release vendors an
  old setuptools of its own (pip 26.3.1 carries 70.3.0, CVE-2025-47273),
  and nothing runs pip there (uv installs the dependencies).
- **Redis:** the newest `redis:8-alpine` digest (Alpine 3.23.8, Redis
  8.12.2) still ships busybox 1.37.0-r30 with 3 HIGH (9 findings over
  busybox, busybox-binsh, ssl_client) fixed in Alpine but not yet in an
  upstream Redis build. Pinned anyway; the user chose (21 Dec) to wait
  for upstream and move the digest when a rebuilt image ships, rather
  than a derived image with `apk upgrade`.
- **CI:** an amd64 build loaded into Docker, one listing step, one gate
  (`ignore-unfixed`, exit 1, scanners `vuln,secret`).
  `aquasecurity/trivy-action` pinned to
  `ed142fd0673e97e23eac54620cfb913e5ce36c25` (v0.36.0), Trivy v0.77.0.
  After two code reviews of PR #23 (21 Dec):
  - `release.yml` builds once, scans what it built, then tags. Each
    build job pushes its image by digest only (no tag), and Trivy scans
    that digest on every platform (amd64 and arm64). `tag-images` gives
    X.Y.Z, X.Y, X and `latest` with `docker buildx imagetools create`
    only when all three scans pass. So the image that ships is the one
    scanned, and a release never has only some of its images. A failed
    scan leaves an untagged digest in GHCR, safe to delete. Rehearsed
    locally against a throwaway registry (push by digest, scan both
    platforms from the digest, the tag script in bash).
  - The `apk upgrade` / `apt-get upgrade` layer sits after
    `ARG CACHE_DATE`; CI passes the day (UTC) plus the run attempt, so
    the GHA cache cannot keep a stale patch layer past a day, and
    "Re-run failed jobs" redoes it.
  - `pr-validate.yml` pushes nothing: it still builds an amd64 image for
    the scan, then the multi-arch build.
  - Secrets are scanned too, matching the `security-check` skill.
  - Still open: the tag and GitHub Release are cut before the images
    are built (as before WP-16), so a failed scan leaves a Release
    without images until a fix lands or the run is re-run.
- **README:** no Postgres note; the README has no troubleshooting entry
  for it and `docker compose pull` already refreshes the dev-only tag.

Results: `/Users/Project/IAII/evidence/2026-12-21-security-updates/`.
