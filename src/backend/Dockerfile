# The migrate image: applies the Alembic migrations to the database in
# DATABASE_URL, then exits. Compose runs it before the Go API starts.
FROM python:3.11-slim-bookworm

# PYTHONPATH=/app so "from backend..." imports resolve (the source is
# copied to /app/backend below).
ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1 \
    PYTHONPATH=/app \
    UV_PROJECT_ENVIRONMENT=/usr/local \
    UV_COMPILE_BYTECODE=1 \
    UV_LINK_MODE=copy

WORKDIR /app

# Take the latest Debian patches (WP-16, D-039 Q-3). Most of this base's
# HIGH findings have no fix published; WP-15 removes the image (D-033).
# CI passes the day as CACHE_DATE, so the cached layer is redone at
# least once a day.
ARG CACHE_DATE=unset
RUN echo "patches as of ${CACHE_DATE}" \
    && apt-get update \
    && apt-get upgrade -y --no-install-recommends \
    && rm -rf /var/lib/apt/lists/*

COPY --from=ghcr.io/astral-sh/uv:0.12.12 /uv /uvx /bin/

COPY pyproject.toml uv.lock ./backend/
RUN uv sync --project backend --frozen --no-install-project

# The base image's setuptools vendors old wheel and jaraco.context (HIGH,
# fixed upstream): take the newest setuptools and wheel. pip goes: uv
# installs the dependencies and nothing runs pip here, while every pip
# vendors an old setuptools of its own (WP-16, D-039 Q-3).
RUN pip install --no-cache-dir --root-user-action=ignore --upgrade setuptools wheel \
    && pip uninstall -y --root-user-action=ignore pip

COPY . ./backend

RUN useradd -m -u 1000 appuser && chown -R appuser:appuser /app
USER appuser

CMD ["alembic", "-c", "backend/alembic.ini", "upgrade", "head"]
