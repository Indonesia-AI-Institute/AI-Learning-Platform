package repository

import (
	"context"
	"net/url"
	"os"
	"strings"
	"testing"

	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/migrations"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// pgDB is a freshly migrated POSTGRES_TEST_URL database (skipped without
// it). Its name must contain "test": the public schema is dropped first.
// Tests that share it must not run in parallel.
func pgDB(t *testing.T) *gorm.DB {
	t.Helper()
	raw := os.Getenv("POSTGRES_TEST_URL")
	if raw == "" {
		t.Skip("POSTGRES_TEST_URL not set")
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.TrimPrefix(u.Path, "/"), "test") {
		t.Fatalf("refusing to run: database %q is not a test database", u.Path)
	}
	// Its own database next to the given one, so this package and the
	// migrations package (which drops the given one's schema) can run at
	// the same time under `go test ./...`.
	admin, err := utils.InitDB(&utils.Config{DatabaseURL: raw})
	if err != nil {
		t.Fatal(err)
	}
	name := strings.TrimPrefix(u.Path, "/") + "_repository"
	var exists bool
	if err := admin.Raw("SELECT EXISTS (SELECT 1 FROM pg_database WHERE datname = ?)", name).Scan(&exists).Error; err != nil {
		t.Fatal(err)
	}
	if !exists {
		if err := admin.Exec(`CREATE DATABASE "` + name + `"`).Error; err != nil {
			t.Fatal(err)
		}
	}
	if adminDB, err := admin.DB(); err == nil {
		_ = adminDB.Close()
	}
	u.Path = "/" + name
	db, err := utils.InitDB(&utils.Config{DatabaseURL: u.String()})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.Exec("DROP SCHEMA public CASCADE; CREATE SCHEMA public").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := migrations.Run(context.Background(), sqlDB); err != nil {
		t.Fatal(err)
	}
	return db
}

// pgExec runs statements and fails the test on the first error.
func pgExec(t *testing.T, db *gorm.DB, statements ...string) {
	t.Helper()
	for _, s := range statements {
		if err := db.Exec(s).Error; err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}
