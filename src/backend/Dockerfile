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

COPY --from=ghcr.io/astral-sh/uv:0.12.12 /uv /uvx /bin/

COPY pyproject.toml uv.lock ./backend/
RUN uv sync --project backend --frozen --no-install-project

COPY . ./backend

RUN useradd -m -u 1000 appuser && chown -R appuser:appuser /app
USER appuser

CMD ["alembic", "-c", "backend/alembic.ini", "upgrade", "head"]
