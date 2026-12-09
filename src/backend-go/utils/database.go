package utils

import (
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// SchemaRevision is the Alembic revision these models were written against.
// The schema is owned by the Python backend's Alembic migrations
// (src/backend/alembic); this service never creates or alters tables.
const SchemaRevision = "c4a9e2d17f58"

// Now is the timestamp used for every write. Postgres stores microseconds,
// so truncating here keeps the value returned in a response identical to
// the one a later read returns.
func Now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

// InitDB connects to PostgreSQL. Only PostgreSQL is supported: the schema
// uses native UUID and enum types.
func InitDB(cfg *Config) (*gorm.DB, error) {
	dsn, err := PostgresDSN(cfg.DatabaseURL)
	if err != nil {
		return nil, err
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{
		NowFunc:        Now,
		Logger:         logger.Default.LogMode(logger.Warn),
		TranslateError: true,
	})
	if err != nil {
		return nil, err
	}
	sqlDB, err := db.DB()
	if err != nil {
		return nil, err
	}
	sqlDB.SetMaxIdleConns(10)
	sqlDB.SetMaxOpenConns(50)
	sqlDB.SetConnMaxLifetime(time.Hour)
	return db, nil
}

// CheckSchema fails when the Alembic-managed schema is missing, and reports
// whether its revision differs from SchemaRevision (the models may be out
// of date, but the service can still start).
func CheckSchema(db *gorm.DB) (revision string, matches bool, err error) {
	if err := db.Raw("SELECT version_num FROM alembic_version LIMIT 1").Scan(&revision).Error; err != nil {
		return "", false, fmt.Errorf("database schema not found (run the Alembic migrations in "+
			"src/backend first: alembic upgrade head): %w", err)
	}
	if revision == "" {
		return "", false, errors.New("alembic_version is empty: run the Alembic migrations in src/backend first")
	}
	return revision, revision == SchemaRevision, nil
}

// PostgresDSN accepts the Python backend's SQLAlchemy URL
// (postgresql+asyncpg://user:pass@host:5432/db) and returns one pgx
// understands.
func PostgresDSN(databaseURL string) (string, error) {
	u, err := url.Parse(databaseURL)
	if err != nil {
		return "", fmt.Errorf("DATABASE_URL: %w", err)
	}
	scheme, _, _ := strings.Cut(u.Scheme, "+")
	if scheme != "postgresql" && scheme != "postgres" {
		return "", fmt.Errorf("DATABASE_URL: unsupported scheme %q (PostgreSQL only)", u.Scheme)
	}
	u.Scheme = "postgres"
	// asyncpg spells TLS as ?ssl=...; pgx as ?sslmode=...
	q := u.Query()
	if ssl := q.Get("ssl"); ssl != "" {
		q.Del("ssl")
		switch strings.ToLower(ssl) {
		case "true", "require":
			q.Set("sslmode", "require")
		case "false", "disable":
			q.Set("sslmode", "disable")
		default:
			q.Set("sslmode", ssl)
		}
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}
