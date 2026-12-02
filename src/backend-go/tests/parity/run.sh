#!/bin/sh
# Runs the parity test: the Python API image and this Go backend side by
# side on one throwaway Postgres, with a fake LLM, then compares every
# response. Nothing touches the dev stack or its database.
#
#   tests/parity/run.sh                       # from src/backend-go
#   PY_IMAGE=... tests/parity/run.sh          # skip building src/backend
#   GO_IMAGE=ai-learning-platform-api-go:dev tests/parity/run.sh
#                     # test the Go Docker image instead of a local build
#
# The Python image is built from src/backend by default, because its
# entrypoint applies the Alembic migrations both backends run on: a
# published image can lag behind the migrations in the repository.
set -eu
cd "$(dirname "$0")/../.."

NET=aolp-parity
DB=aolp-parity-db
PY=aolp-parity-py
GO=aolp-parity-go
GO_IMAGE=${GO_IMAGE:-}
PY_IMAGE=${PY_IMAGE:-}
SECRET=parity-only-secret-key-0123456789abcdef
# Go only: lets the tests create the first admin through /setup.
SETUP_CODE=PARITY-SETUP-CODE
ORIGINS='["http://localhost:3000"]'
TMP=$(mktemp -d)
GO_PID=

cleanup() {
	[ -n "$GO_PID" ] && kill "$GO_PID" 2>/dev/null || true
	docker rm -f "$GO" "$PY" "$DB" >/dev/null 2>&1 || true
	docker network rm "$NET" >/dev/null 2>&1 || true
}
trap cleanup EXIT INT TERM

wait_for() { # url, name
	for _ in $(seq 1 90); do
		curl -fs "$1" >/dev/null 2>&1 && return 0
		sleep 1
	done
	echo "$2 did not come up" >&2
	return 1
}

if [ -z "$PY_IMAGE" ]; then
	PY_IMAGE=aolp-parity-py:local
	echo "building the Python image from src/backend ..."
	docker build -q -t "$PY_IMAGE" ../backend >/dev/null
fi

docker network create "$NET" >/dev/null
docker run -d --name "$DB" --network "$NET" -p 127.0.0.1:5434:5432 \
	-e POSTGRES_USER=parity -e POSTGRES_PASSWORD=parity -e POSTGRES_DB=parity postgres:15-alpine >/dev/null
until docker exec "$DB" pg_isready -U parity -d parity >/dev/null 2>&1; do sleep 1; done

# The Python image runs the Alembic migrations on start, creating the
# schema both backends use.
docker run -d --name "$PY" --network "$NET" -p 127.0.0.1:8100:8000 \
	--add-host=host.docker.internal:host-gateway \
	-e DATABASE_URL="postgresql+asyncpg://parity:parity@$DB:5432/parity" \
	-e SECRET_KEY="$SECRET" -e CORS_ORIGINS="$ORIGINS" \
	-e DEFAULT_LLM_PROVIDER=custom -e DEFAULT_LLM_MODEL=fake-model \
	-e CUSTOM_LLM_BASE_URL=http://host.docker.internal:8300/py/v1 \
	"$PY_IMAGE" >/dev/null
wait_for http://127.0.0.1:8100/api/v1/health/live "Python backend" || { docker logs "$PY" | tail -30; exit 1; }

if [ -n "$GO_IMAGE" ]; then
	docker run -d --name "$GO" --network "$NET" -p 127.0.0.1:8200:8000 \
		--add-host=host.docker.internal:host-gateway \
		-e DATABASE_URL="postgresql+asyncpg://parity:parity@$DB:5432/parity" \
		-e SECRET_KEY="$SECRET" -e CORS_ORIGINS="$ORIGINS" \
		-e DEFAULT_LLM_PROVIDER=custom -e DEFAULT_LLM_MODEL=fake-model \
		-e CUSTOM_LLM_BASE_URL=http://host.docker.internal:8300/go/v1 -e PORT=8000 \
		-e SETUP_CODE="$SETUP_CODE" \
		"$GO_IMAGE" >/dev/null
	wait_for http://127.0.0.1:8200/api/v1/health/live "Go backend" || { docker logs "$GO" | tail -30; exit 1; }
else
	# The Go backend runs from an empty directory with a clean
	# environment, so no .env.be from the repository is picked up.
	go build -o "$TMP/backend-go" .
	(
		cd "$TMP"
		exec env -i PATH="$PATH" HOME="$HOME" \
			DATABASE_URL="postgresql+asyncpg://parity:parity@127.0.0.1:5434/parity" \
			SECRET_KEY="$SECRET" CORS_ORIGINS="$ORIGINS" \
			DEFAULT_LLM_PROVIDER=custom DEFAULT_LLM_MODEL=fake-model \
			CUSTOM_LLM_BASE_URL=http://127.0.0.1:8300/go/v1 SETUP_CODE="$SETUP_CODE" \
			HOST=127.0.0.1 PORT=8200 ./backend-go
	) >"$TMP/backend-go.log" 2>&1 &
	GO_PID=$!
	wait_for http://127.0.0.1:8200/api/v1/health/live "Go backend" || { cat "$TMP/backend-go.log"; exit 1; }
fi

status=0
OUT="${PARITY_OUT:-$TMP/parity.json}"
PY_BASE=http://127.0.0.1:8100 GO_BASE=http://127.0.0.1:8200 FAKE_LLM_ADDR=0.0.0.0:8300 \
	PARITY_OUT="$OUT" SETUP_CODE="$SETUP_CODE" \
	go test -tags parity -count=1 -v ./tests/parity/ || status=$?
docker logs "$PY" >"${OUT%.json}.python.log" 2>&1 || true
if [ -n "$GO_IMAGE" ]; then docker logs "$GO" >"${OUT%.json}.go.log" 2>&1 || true; else cp "$TMP/backend-go.log" "${OUT%.json}.go.log"; fi
echo "transcript: $OUT (backend logs alongside)"
if [ "$status" -ne 0 ]; then
	echo "--- Go backend log (last 40 lines)"
	if [ -n "$GO_IMAGE" ]; then docker logs "$GO" 2>&1 | tail -40; else tail -40 "$TMP/backend-go.log"; fi
	echo "--- Python backend log (last 60 lines, polls left out)"
	docker logs "$PY" 2>&1 | grep -v 'GET /api/v1/analytics/me/classifications' | tail -60
fi
exit "$status"
