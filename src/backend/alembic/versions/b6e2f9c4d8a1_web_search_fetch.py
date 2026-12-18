"""Web search and fetch (PRD P-6, P-7, AGENT-FIELDS; WP-5b, D-035).

- `school_settings` gains the Web search and Web fetch settings: on or
  off, the search provider and its key (sealed like a provider key:
  `*_key_enc` under ENCRYPTION_KEY, `*_key_mask` for the screen), Google's
  search engine ID, SearXNG's instance URL, results per search (1..10),
  safe search, blocked domains; the fetch mode (direct or a reader
  service), the reader service and its key, timeout (1..30 s), max page
  size (1..5 MB), robots.txt and allowed domains. Both start off.
- `tutor_agents.web_search`, `tutor_agents.web_fetch`: the per-agent
  switches, off for every existing agent.
- `chat_histories.sources`: the pages a tutor reply searched or read,
  as JSON; null for every existing message.

Defaulted or nullable columns only, no data moves. Downgrade drops them.

Revision ID: b6e2f9c4d8a1
Revises: a7d2c5e9b3f1
Create Date: 2026-12-17 18:00:00.000000

"""

from typing import Sequence, Union

import sqlalchemy as sa
from sqlalchemy.dialects import postgresql

from alembic import op

# revision identifiers, used by Alembic.
revision: str = "b6e2f9c4d8a1"
down_revision: Union[str, Sequence[str], None] = "a7d2c5e9b3f1"
branch_labels: Union[str, Sequence[str], None] = None
depends_on: Union[str, Sequence[str], None] = None

_TEXT_LIST = postgresql.ARRAY(sa.Text())

_SETTINGS = [
    sa.Column("web_search_enabled", sa.Boolean(), server_default=sa.false(), nullable=False),
    sa.Column("web_search_provider", sa.String(length=16), server_default="tavily", nullable=False),
    sa.Column("web_search_key_enc", sa.LargeBinary(), nullable=True),
    sa.Column("web_search_key_mask", sa.String(length=16), nullable=True),
    sa.Column("web_search_engine_id", sa.String(length=200), nullable=True),
    sa.Column("web_search_url", sa.String(length=500), nullable=True),
    sa.Column("web_search_results", sa.SmallInteger(), server_default="5", nullable=False),
    sa.Column("web_search_safe", sa.Boolean(), server_default=sa.true(), nullable=False),
    sa.Column("web_search_blocked", _TEXT_LIST, server_default="{}", nullable=False),
    sa.Column("web_fetch_enabled", sa.Boolean(), server_default=sa.false(), nullable=False),
    sa.Column("web_fetch_mode", sa.String(length=8), server_default="direct", nullable=False),
    sa.Column("web_fetch_reader", sa.String(length=16), server_default="jina", nullable=False),
    sa.Column("web_fetch_key_enc", sa.LargeBinary(), nullable=True),
    sa.Column("web_fetch_key_mask", sa.String(length=16), nullable=True),
    sa.Column("web_fetch_timeout", sa.SmallInteger(), server_default="15", nullable=False),
    sa.Column("web_fetch_max_mb", sa.SmallInteger(), server_default="2", nullable=False),
    sa.Column("web_fetch_robots", sa.Boolean(), server_default=sa.true(), nullable=False),
    sa.Column("web_fetch_allowed", _TEXT_LIST, server_default="{}", nullable=False),
]

_CHECKS = {
    "ck_school_settings_web_search_provider": (
        "web_search_provider IN ('tavily', 'brave', 'serpapi', 'google', 'searxng')"
    ),
    "ck_school_settings_web_search_results": "web_search_results BETWEEN 1 AND 10",
    "ck_school_settings_web_fetch_mode": "web_fetch_mode IN ('direct', 'reader')",
    "ck_school_settings_web_fetch_reader": "web_fetch_reader IN ('jina', 'firecrawl')",
    "ck_school_settings_web_fetch_timeout": "web_fetch_timeout BETWEEN 1 AND 30",
    "ck_school_settings_web_fetch_max_mb": "web_fetch_max_mb BETWEEN 1 AND 5",
}


def upgrade() -> None:
    for col in _SETTINGS:
        op.add_column("school_settings", col)
    for name, condition in _CHECKS.items():
        op.create_check_constraint(name, "school_settings", condition)
    for name in ("web_search", "web_fetch"):
        op.add_column(
            "tutor_agents",
            sa.Column(name, sa.Boolean(), server_default=sa.false(), nullable=False),
        )
    op.add_column(
        "chat_histories",
        sa.Column("sources", postgresql.JSONB(astext_type=sa.Text()), nullable=True),
    )


def downgrade() -> None:
    op.drop_column("chat_histories", "sources")
    for name in ("web_fetch", "web_search"):
        op.drop_column("tutor_agents", name)
    for name in reversed(list(_CHECKS)):
        op.drop_constraint(name, "school_settings", type_="check")
    for col in reversed(_SETTINGS):
        op.drop_column("school_settings", col.name)
