package migrations_test

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/migrations"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

func TestDecide(t *testing.T) {
	cases := []struct {
		name  string
		state migrations.State
		want  migrations.Action
	}{
		{"goose table: up", migrations.State{GooseTable: true, PublicTables: 30}, migrations.ActionUp},
		{"goose and a leftover alembic table: goose wins",
			migrations.State{GooseTable: true, AlembicTable: true, AlembicRevision: "x", PublicTables: 30},
			migrations.ActionUp},
		{"alembic head: stamp",
			migrations.State{AlembicTable: true, AlembicRevision: migrations.AlembicHead, PublicTables: 30},
			migrations.ActionStamp},
		{"older alembic revision: refuse",
			migrations.State{AlembicTable: true, AlembicRevision: "b6e2f9c4d8a1", PublicTables: 30},
			migrations.ActionRefuseOld},
		{"empty alembic table: refuse",
			migrations.State{AlembicTable: true, PublicTables: 1}, migrations.ActionRefuseOld},
		{"empty database: fresh", migrations.State{}, migrations.ActionFresh},
		{"someone else's tables: refuse", migrations.State{PublicTables: 2}, migrations.ActionRefuseForeign},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := migrations.Decide(c.state); got != c.want {
				t.Fatalf("Decide(%+v) = %v, want %v", c.state, got, c.want)
			}
		})
	}
}

var fileName = regexp.MustCompile(`^\d{5}_[a-z0-9_]+\.sql$`)

// TestFiles keeps the embedded files in the shape goose and Latest expect:
// numbered from 1 without gaps, each with an Up and a Down.
func TestFiles(t *testing.T) {
	names, err := fs.Glob(migrations.Files(), "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	latest := migrations.Latest()
	if int(latest) != len(names) {
		t.Fatalf("Latest() = %d with %d files: numbers must run 1..n without gaps", latest, len(names))
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			if !fileName.MatchString(name) {
				t.Fatalf("%s is not NNNNN_<what>.sql", name)
			}
			b, err := fs.ReadFile(migrations.Files(), name)
			if err != nil {
				t.Fatal(err)
			}
			for _, marker := range []string{"-- +goose Up", "-- +goose Down"} {
				if !strings.Contains(string(b), marker) {
					t.Fatalf("%s has no %q", name, marker)
				}
			}
		})
	}
}

// --- against a real Postgres (POSTGRES_TEST_URL, skipped without it) ---

// testDB connects to POSTGRES_TEST_URL and empties its public schema. The
// database's name must contain "test": these tests drop every table.
func testDB(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", testDSN(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	exec(t, db, "DROP SCHEMA public CASCADE", "CREATE SCHEMA public")
	return db
}

// testDSN is POSTGRES_TEST_URL as a pgx DSN, refusing a database whose
// name lacks "test".
func testDSN(t *testing.T) string {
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
		t.Fatalf("refusing to run: database %q is not a test database (its name must contain "+
			"\"test\"); these tests drop every table", u.Path)
	}
	dsn, err := utils.PostgresDSN(raw)
	if err != nil {
		t.Fatal(err)
	}
	return dsn
}

func exec(t *testing.T, db *sql.DB, statements ...string) {
	t.Helper()
	for _, s := range statements {
		if _, err := db.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
}

func one(t *testing.T, db *sql.DB, query string) string {
	t.Helper()
	var v sql.NullString
	if err := db.QueryRow(query).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	if !v.Valid {
		return "<null>"
	}
	return v.String
}

func migrate(t *testing.T, db *sql.DB) migrations.Result {
	t.Helper()
	res, err := migrations.Run(context.Background(), db)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return res
}

// alembicHead makes the database an Alembic-managed one at AlembicHead:
// the baseline (whose schema equals that head, proven once with pg_dump)
// with alembic_version instead of goose's table.
func alembicHead(t *testing.T, db *sql.DB, revision string) {
	t.Helper()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files(),
		goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.UpTo(context.Background(), 1); err != nil {
		t.Fatal(err)
	}
	exec(t, db,
		"DROP TABLE "+migrations.VersionTable,
		"CREATE TABLE alembic_version (version_num varchar(32) NOT NULL PRIMARY KEY)",
		"INSERT INTO alembic_version VALUES ('"+revision+"')",
	)
}

const (
	teacherID = "00000000-0000-4000-8000-000000000001"
	studentID = "00000000-0000-4000-8000-000000000002"
	adminID   = "00000000-0000-4000-8000-000000000003"
	agentID   = "00000000-0000-4000-8000-000000000011"
	classID   = "00000000-0000-4000-8000-000000000021"
	taskID    = "00000000-0000-4000-8000-000000000031"
	chatID    = "00000000-0000-4000-8000-000000000041"
	messageID = "00000000-0000-4000-8000-000000000051"
)

func user(id, role string) string {
	return "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status) " +
		"VALUES ('" + id + "', 'U', '" + id + "@x.id', 'h', '" + role + "', false, 'ACTIVE')"
}

// seed is a teacher's class with one task and a student's chat with one
// message, plus an admin.
var seed = []string{
	user(teacherID, "TEACHER"), user(studentID, "STUDENT"), user(adminID, "ADMIN"),
	"INSERT INTO tutor_agents (id, number, name, persona) VALUES ('" + agentID + "', 9101, 'A', 'p')",
	"INSERT INTO classes (id, number, name, owner_id, start_date, end_date) VALUES ('" + classID +
		"', 9101, 'C', '" + teacherID + "', '2026-12-01', '2026-12-31')",
	"INSERT INTO tasks (id, class_id, title, is_active, agent_id) VALUES ('" + taskID + "', '" +
		classID + "', 'T', true, '" + agentID + "')",
	"INSERT INTO chat_sessions (id, student_id, task_id, is_active) VALUES ('" + chatID + "', '" +
		studentID + "', '" + taskID + "', true)",
	"INSERT INTO chat_histories (id, session_id, user_id, role, content, message_index, status, " +
		"input_tokens, output_tokens, latency_ms) VALUES ('" + messageID + "', '" + chatID + "', '" +
		studentID + "', 'USER', 'Hi', 0, 'COMPLETED', 0, 0, 0)",
}

func TestRun(t *testing.T) {
	cases := []struct {
		name        string
		prepare     func(t *testing.T, db *sql.DB)
		wantErr     error
		wantStamped bool
		wantApplied int
	}{
		{name: "empty database: every file applied", prepare: func(*testing.T, *sql.DB) {},
			wantApplied: latest(t)},
		{name: "run again: nothing applied", prepare: func(t *testing.T, db *sql.DB) { migrate(t, db) },
			wantApplied: 0},
		{name: "Alembic head with data: stamped, data kept",
			prepare:     func(t *testing.T, db *sql.DB) { alembicHead(t, db, migrations.AlembicHead); exec(t, db, seed...) },
			wantStamped: true, wantApplied: latest(t) - 1},
		{name: "older Alembic revision: refused",
			prepare: func(t *testing.T, db *sql.DB) { alembicHead(t, db, "b6e2f9c4d8a1") },
			wantErr: migrations.ErrOldAlembic},
		{name: "someone else's tables: refused",
			prepare: func(t *testing.T, db *sql.DB) { exec(t, db, "CREATE TABLE foo (id int)") },
			wantErr: migrations.ErrForeign},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := testDB(t)
			c.prepare(t, db)
			before := counts(t, db)
			res, err := migrations.Run(context.Background(), db)
			if c.wantErr != nil {
				if !errors.Is(err, c.wantErr) {
					t.Fatalf("Run error = %v, want %v", err, c.wantErr)
				}
				if after := counts(t, db); after != before {
					t.Fatalf("a refused run changed the database:\nbefore %s\nafter  %s", before, after)
				}
				if got := one(t, db, "SELECT to_regclass('public."+migrations.VersionTable+"')::text"); got != "<null>" {
					t.Fatal("a refused run created goose's table")
				}
				return
			}
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if res.Stamped != c.wantStamped || len(res.Applied) != c.wantApplied {
				t.Fatalf("stamped %v applied %v, want stamped %v and %d files",
					res.Stamped, res.Applied, c.wantStamped, c.wantApplied)
			}
			if res.Version != int64(latest(t)) {
				t.Fatalf("version %d, want %d", res.Version, latest(t))
			}
			if got := one(t, db, "SELECT to_regclass('public.alembic_version')::text"); got != "<null>" {
				t.Fatal("alembic_version is still there")
			}
			if c.wantStamped {
				if after := counts(t, db); after != before {
					t.Fatalf("stamping changed rows:\nbefore %s\nafter  %s", before, after)
				}
			}
		})
	}
}

// TestRunAtOnce: the advisory lock makes every other run wait and then
// find nothing to do.
func TestRunAtOnce(t *testing.T) {
	for _, c := range []struct {
		name string
		runs int
	}{
		{"two runs", 2},
		{"four runs", 4},
	} {
		t.Run(c.name, func(t *testing.T) {
			db := testDB(t)
			var wg sync.WaitGroup
			results := make([]migrations.Result, c.runs)
			errs := make([]error, c.runs)
			for i := range c.runs {
				wg.Go(func() { results[i], errs[i] = migrations.Run(context.Background(), db) })
			}
			wg.Wait()
			total := 0
			for i := range c.runs {
				if errs[i] != nil {
					t.Fatalf("run %d: %v", i, errs[i])
				}
				total += len(results[i].Applied)
			}
			if total != latest(t) {
				t.Fatalf("the runs applied %d files together, want %d", total, latest(t))
			}
		})
	}
}

func latest(t *testing.T) int {
	t.Helper()
	return int(migrations.Latest())
}

// counts lists every public table with its row count, version tables
// left out, as one comparable string.
func counts(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query(`SELECT tablename FROM pg_tables WHERE schemaname = 'public'
		AND tablename NOT IN ('alembic_version', '` + migrations.VersionTable + `') ORDER BY tablename`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	_ = rows.Close()
	var b strings.Builder
	for _, n := range tables {
		b.WriteString(n + "=" + one(t, db, "SELECT count(*)::text FROM public."+n) + " ")
	}
	return b.String()
}
