package migrations_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/migrations"
)

// Run and Open against a mocked PostgreSQL: which action each state of the
// database leads to, and that a failing statement stops the run. Whether
// the SQL files themselves are right is for the tests on POSTGRES_TEST_URL.

const (
	lockSQL    = `SELECT pg_advisory_lock($1)`
	stateSQL   = `SELECT to_regclass('public.goose_db_version') IS NOT NULL`
	alembicSQL = `SELECT version_num FROM public.alembic_version`
	stampSQL   = `CREATE TABLE public.goose_db_version`
	appliedSQL = `SELECT version_id, is_applied from goose_db_version ORDER BY id DESC`
	versionSQL = `SELECT max(version_id) FROM goose_db_version`
)

func state(goose, alembic bool, tables int) dbtest.Step {
	return dbtest.Q(stateSQL, dbtest.Row{"a_goose": goose, "b_alembic": alembic, "c_tables": tables})
}

// applied is goose's table with these versions and, afterwards, the newest.
func applied(versions ...int64) []dbtest.Step {
	rows := []dbtest.Row{{"version_id": int64(0), "is_applied": true}}
	for _, v := range versions {
		rows = append([]dbtest.Row{{"version_id": v, "is_applied": true}}, rows...)
	}
	for i, r := range rows { // goose reads the version first; columns go by name
		rows[i] = dbtest.Row{"a_version_id": r["version_id"], "b_is_applied": r["is_applied"]}
	}
	return []dbtest.Step{dbtest.Q(`SELECT EXISTS ( SELECT 1 FROM pg_tables`, dbtest.Row{"exists": true}),
		dbtest.Q(appliedSQL, rows...), dbtest.Q(versionSQL, dbtest.Row{"max": migrations.Latest()})}
}

func TestRunOnAMockedDatabase(t *testing.T) {
	head := dbtest.Q(alembicSQL, dbtest.Row{"version_num": migrations.AlembicHead})
	newest := migrations.Latest()
	var all []int64
	for v := range newest {
		all = append(all, v+1)
	}
	with := func(first dbtest.Step, rest ...dbtest.Step) []dbtest.Step {
		return append([]dbtest.Step{first}, rest...)
	}
	for _, c := range []struct {
		name    string
		steps   []dbtest.Step
		stamped bool
		applied int64
		version int64
		err     string
	}{
		{"empty database: every file", with(state(false, false, 0), applied()...), false, newest, newest, ""},
		{"up to date: nothing", with(state(true, false, 30), applied(all...)...), false, 0, newest, ""},
		{"at the Alembic head: stamped, then the rest", with(state(false, true, 30), append(applied(1), head)...), true, newest - 1, newest, ""},
		{"an older Alembic revision", with(state(false, true, 30), dbtest.Q(alembicSQL, dbtest.Row{"version_num": "b6e2f9c4d8a1"})), false, 0, 0,
			migrations.ErrOldAlembic.Error()},
		{"an empty Alembic table", with(state(false, true, 1), dbtest.Q(alembicSQL)), false, 0, 0, migrations.ErrOldAlembic.Error()},
		{"someone else's tables", with(state(false, false, 2)), false, 0, 0, migrations.ErrForeign.Error()},
		{"no lock", with(dbtest.X(lockSQL, 0).Fails(dbtest.ErrDB)), false, 0, 0, "taking the migration lock"},
		{"the state cannot be read", with(dbtest.Q(stateSQL).Fails(dbtest.ErrDB)), false, 0, 0, "reading the database's state"},
		{"the Alembic revision cannot be read", with(state(false, true, 1), dbtest.Q(alembicSQL).Fails(dbtest.ErrDB)), false, 0, 0, "reading alembic_version"},
		{"the stamp cannot begin", with(state(false, true, 1), head, dbtest.X("begin", 0).Fails(dbtest.ErrDB)), false, 0, 0, "stamping the baseline"},
		{"the stamp fails", with(state(false, true, 1), head, dbtest.X(stampSQL, 0).Fails(dbtest.ErrDB)), false, 0, 0, "stamping the baseline"},
		{"a file fails", with(state(true, false, 30), append(applied(all[:newest-1]...), dbtest.X("begin", 0).Fails(dbtest.ErrDB))...), false, 0, 0, "database failure"},
	} {
		t.Run(c.name, func(t *testing.T) {
			db, err := migrations.Open(dbtest.Server(t, c.steps...), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			res, err := migrations.Run(context.Background(), db)
			if (err == nil) != (c.err == "") || (err != nil && !strings.Contains(err.Error(), c.err)) {
				t.Fatalf("error = %v, want %q", err, c.err)
			}
			if res.Stamped != c.stamped || int64(len(res.Applied)) != c.applied || res.Version != c.version || !slices.IsSorted(res.Applied) {
				t.Fatalf("got %+v, want stamped %v, %d files, version %d", res, c.stamped, c.applied, c.version)
			}
		})
	}
	t.Run("no connection", func(t *testing.T) {
		db, err := migrations.Open("postgres://u:p@127.0.0.1:1/db?sslmode=disable", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := migrations.Run(context.Background(), db); err == nil {
			t.Fatal("Run had no error")
		}
	})
}

func TestOpen(t *testing.T) {
	var heard []string
	listen := func(msg string) { heard = append(heard, msg) }
	url := dbtest.Server(t, dbtest.X("DO", 0).Notice("two ID numbers changed"))
	for _, c := range []struct {
		name, dsn string
		onNotice  func(string)
		heard     int
		ok        bool
	}{
		{"notices are handed over (00003)", url, listen, 1, true},
		{"nobody listens", url, nil, 0, true},
		{"not a connection string", "postgres://h:port/db", nil, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			heard = nil
			db, err := migrations.Open(c.dsn, c.onNotice)
			if (err == nil) != c.ok {
				t.Fatalf("Open = %v", err)
			}
			if !c.ok {
				return
			}
			defer db.Close()
			if _, err := db.Exec("DO $$ BEGIN END $$"); err != nil {
				t.Fatal(errors.Unwrap(err), err)
			}
			if len(heard) != c.heard {
				t.Fatalf("heard %q, want %d", heard, c.heard)
			}
		})
	}
}
