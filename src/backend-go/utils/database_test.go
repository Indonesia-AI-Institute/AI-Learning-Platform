package utils

import (
	"strings"
	"testing"
	"time"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/migrations"
)

func TestPostgresDSN(t *testing.T) {
	for _, c := range []struct{ name, in, want, err string }{
		{"SQLAlchemy URL", "postgresql+asyncpg://u:p@h:5432/db", "postgres://u:p@h:5432/db", ""},
		{"ssl=true", "postgres://h/db?ssl=true", "postgres://h/db?sslmode=require", ""},
		{"ssl=require", "postgres://h/db?ssl=require", "postgres://h/db?sslmode=require", ""},
		{"ssl=disable", "postgres://h/db?ssl=disable", "postgres://h/db?sslmode=disable", ""},
		{"another mode", "postgres://h/db?ssl=verify-full&x=1", "postgres://h/db?sslmode=verify-full&x=1", ""},
		{"another database", "mysql://h/db", "", `DATABASE_URL: unsupported scheme "mysql" (PostgreSQL only)`},
		{"not a URL", "postgres://h:port/db", "", "DATABASE_URL: "},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := PostgresDSN(c.in)
			if got != c.want || (err == nil) != (c.err == "") || (err != nil && !strings.HasPrefix(err.Error(), c.err)) {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestInitDB(t *testing.T) {
	for _, c := range []struct{ name, url, err string }{
		{"connects", dbtest.Server(t, dbtest.N("SELECT count(*)", 5)), ""},
		{"a URL of another database", "mysql://h/db", "unsupported scheme"},
		{"nothing listens", "postgres://u:p@127.0.0.1:1/db?sslmode=disable", "refused"},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, err := InitDB(&Config{DatabaseURL: c.url})
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Fatalf("error = %v, want %q", err, c.err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			conn, _ := db.DB()
			defer conn.Close()
			var n int64
			if err := db.Raw("SELECT count(*) FROM users").Scan(&n).Error; err != nil || n != 5 || conn.Stats().MaxOpenConnections != 50 {
				t.Fatalf("read %d, %v with %d connections at most", n, err, conn.Stats().MaxOpenConnections)
			}
			if at := db.NowFunc(); at.Location() != time.UTC || at.Nanosecond()%1000 != 0 {
				t.Fatalf("write time %v is not UTC in microseconds", at)
			}
		})
	}
}

func TestCheckSchema(t *testing.T) {
	newest := migrations.Latest()
	const read = `SELECT version_id FROM goose_db_version ORDER BY id DESC LIMIT 1`
	for _, c := range []struct {
		name    string
		step    dbtest.Step
		version int64
		err     string
	}{
		{"the newest version", dbtest.Q(read, dbtest.Row{"version_id": newest}), newest, ""},
		{"an older version is only reported", dbtest.Q(read, dbtest.Row{"version_id": 1}), 1, ""},
		{"no version table", dbtest.Q(read).Fails(dbtest.ErrDB), 0, "database schema not found (run `backend-go migrate` first): database failure"},
		{"an empty version table", dbtest.Q(read), 0, "goose_db_version is empty: run `backend-go migrate` first"},
	} {
		t.Run(c.name, func(t *testing.T) {
			version, want, err := CheckSchema(dbtest.Open(t, c.step))
			text := ""
			if err != nil {
				text = err.Error()
			}
			if version != c.version || want != newest || text != c.err {
				t.Fatalf("got %d of %d, %q", version, want, text)
			}
		})
	}
}
