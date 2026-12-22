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

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/migrations"
)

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

// CheckSchema fails when the schema is missing, and reports the database's
// goose version and whether it is the newest migration embedded in this
// binary (the models may be out of date, but the service can still
// start). The schema belongs to the migrations package, applied by
// `backend-go migrate` (WP-15, D-033); this service never alters it.
func CheckSchema(db *gorm.DB) (version, want int64, err error) {
	want, err = migrations.Latest()
	if err != nil {
		return 0, 0, err
	}
	var versions []int64
	q := "SELECT version_id FROM " + migrations.VersionTable + " ORDER BY id DESC LIMIT 1"
	if err := db.Raw(q).Scan(&versions).Error; err != nil {
		return 0, want, fmt.Errorf("database schema not found (run `backend-go migrate` first): %w", err)
	}
	if len(versions) == 0 {
		return 0, want, errors.New(migrations.VersionTable + " is empty: run `backend-go migrate` first")
	}
	return versions[0], want, nil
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
