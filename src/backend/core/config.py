"""Settings for the schema tool: only the database URL.

`src/backend` holds the Alembic migrations and the SQLAlchemy models they
are generated from. The API is the Go service in `src/backend-go`.
"""

from pathlib import Path

from dotenv import load_dotenv
from pydantic_settings import BaseSettings, SettingsConfigDict


def find_project_root(start_path: Path) -> Path:
    # ".git" is the only reliable repo-root marker.
    current = start_path.resolve()
    while current != current.parent:
        if (current / ".git").exists():
            return current
        current = current.parent
    return start_path


CURRENT_FILE = Path(__file__).resolve()
PROJECT_ROOT = find_project_root(CURRENT_FILE)

# Outside Docker, read the repo-root .env.be. Inside the migrate
# container the values come from env_file: and no file is found here.
for env_path in (PROJECT_ROOT / ".env.be", CURRENT_FILE.parents[1] / ".env"):
    if env_path.exists():
        load_dotenv(env_path)
        break


class Settings(BaseSettings):
    # postgresql+asyncpg://user:password@host:port/db
    DATABASE_URL: str

    model_config = SettingsConfigDict(env_file=None, case_sensitive=True, extra="ignore")


settings = Settings()
