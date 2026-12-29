package dbtest

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/stdlib"
)

// recorder is a testing.TB that keeps what a test would report.
type recorder struct {
	testing.TB
	failed   []string
	cleanups []func()
}

func (r *recorder) Helper()                   {}
func (r *recorder) Error(a ...any)            { r.failed = append(r.failed, fmt.Sprint(a...)) }
func (r *recorder) Fatal(a ...any)            { r.Error(a...) }
func (r *recorder) Errorf(f string, a ...any) { r.Error(fmt.Sprintf(f, a...)) }
func (r *recorder) Fatalf(f string, a ...any) { r.Error(fmt.Sprintf(f, a...)) }
func (r *recorder) Cleanup(f func())          { r.cleanups = append(r.cleanups, f) }

// A step that never runs fails the test, and so does an error in the setup.
func TestFailuresAreReported(t *testing.T) {
	for _, c := range []struct {
		name string
		run  func(r *recorder)
		want string
	}{
		{"a step left over", func(r *recorder) { Open(r, X("DELETE FROM users", 1)) }, "remaining expectation"},
		{"every step ran", func(r *recorder) { Open(r, X("DELETE FROM users", 1)).Exec("DELETE FROM users") }, ""},
		{"setup failed", func(r *recorder) { must(r, ErrDB) }, "database failure"},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := &recorder{TB: t}
			c.run(r)
			for _, f := range r.cleanups {
				f()
			}
			got := strings.Join(r.failed, "\n")
			if (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
				t.Fatalf("reported %q, want %q", got, c.want)
			}
		})
	}
}

func TestFaults(t *testing.T) {
	q, x := Q("SELECT 1"), X("UPDATE a", 1)
	show := func(steps []Step) string {
		out := make([]string, len(steps))
		for i, s := range steps {
			out[i] = s.String()
			if s.err != nil {
				out[i] += "!"
			}
		}
		return strings.Join(out, ", ")
	}
	for _, c := range []struct {
		name  string
		steps []Step
		want  []string
	}{
		{"no transaction", []Step{q}, []string{"SELECT 1!"}},
		{"a committed transaction, then a read", Join(Committed(x), []Step{q}), []string{"BEGIN!", "BEGIN, UPDATE a!, ROLLBACK",
			"BEGIN, UPDATE a, COMMIT!", "BEGIN, UPDATE a, COMMIT, SELECT 1!"}},
		{"a rolled back transaction, then a read", Join(Undone(x), []Step{q}), []string{"BEGIN!", "BEGIN, UPDATE a!, ROLLBACK", "BEGIN, UPDATE a, ROLLBACK, SELECT 1!"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got []string
			for _, f := range Faults(c.steps) {
				got = append(got, show(f.Steps))
			}
			if strings.Join(got, "\n") != strings.Join(c.want, "\n") {
				t.Fatalf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		name, expected, actual string
		ok                     bool
	}{
		{"white space counts once", "SELECT a FROM t", "SELECT a\n\tFROM  t", true},
		{"parts in order", "SELECT … WHERE id", "SELECT a FROM t WHERE id = $1", true},
		{"parts out of order", "WHERE … SELECT", "SELECT a FROM t WHERE id", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if err := Match(c.expected, c.actual); (err == nil) != c.ok {
				t.Fatalf("Match = %v", err)
			}
		})
	}
}

type note struct {
	ID        int
	CreatedAt time.Time
}

// A handle answers in the order of its steps, in and out of transactions,
// and hands values over as a driver does.
func TestOpen(t *testing.T) {
	type name string
	n, id := 4, uuid.New()
	db := Open(t, Join(
		Committed(X("UPDATE a", 2).With("x", &n, name("y"), Any)),
		Undone(Q("SELECT a", Row{"a": (*int)(nil), "b": id})),
		Committed(Q(`INSERT INTO "notes"`, Row{"id": 1})),
		[]Step{N("SELECT count(*)", 9).With("x"), X("DELETE", 0).Fails(ErrDuplicate)})...)
	for _, c := range []struct {
		name string
		do   func() (any, error)
		want any
	}{
		{"a write commits", func() (any, error) {
			tx := db.Begin()
			r := tx.Exec("UPDATE a SET b = ?, c = ?, d = ?, e = ?", "x", 4, "y", time.Now())
			return r.RowsAffected, errors.Join(r.Error, tx.Commit().Error)
		}, int64(2)},
		{"a read rolls back", func() (any, error) {
			tx := db.Begin()
			var row struct {
				A *int
				B uuid.UUID
			}
			err := tx.Raw("SELECT a, b").Scan(&row).Error
			return row.A == nil && row.B == id, errors.Join(err, tx.Rollback().Error)
		}, true},
		{"a model gets the time of its write in UTC", func() (any, error) {
			n := note{ID: 1}
			err := db.Create(&n).Error
			return n.CreatedAt.Location() == time.UTC && time.Since(n.CreatedAt) < time.Minute, err
		}, true},
		{"a count", func() (any, error) {
			var n int64
			err := db.Raw("SELECT count(*) FROM a WHERE b = ?", "x").Scan(&n).Error
			return n, err
		}, int64(9)},
		{"a PostgreSQL error", func() (any, error) {
			return errors.Is(db.Exec("DELETE FROM a").Error, ErrDuplicate), nil
		}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got, err := c.do(); err != nil || got != c.want {
				t.Fatalf("got %v, %v; want %v", got, err, c.want)
			}
		})
	}
}

// The mocked server answers a real pgx client in both of its protocols.
func TestServer(t *testing.T) {
	id, at := uuid.New(), time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	url := Server(t,
		Q("SELECT one", Row{"id": id, "n": 7}),
		Q("SELECT nullable", Row{"a": nil, "s": "x"}, Row{"a": nil, "s": "y"}),
		Q("SELECT at WHERE id =", Row{"at": at}),
		X("UPDATE t", 3).Notice("three rows"),
		X("DELETE", 0).Fails(ErrForeignKey),
		X("DROP", 0).Fails(ErrDB))
	for _, mode := range []pgx.QueryExecMode{pgx.QueryExecModeCacheStatement, pgx.QueryExecModeSimpleProtocol, pgx.QueryExecModeDescribeExec} {
		cfg, err := pgx.ParseConfig(url)
		must(t, err)
		cfg.DefaultQueryExecMode = mode
		var notices []string
		cfg.OnNotice = func(_ *pgconn.PgConn, n *pgconn.Notice) { notices = append(notices, n.Message) }
		db := stdlib.OpenDB(*cfg)
		defer db.Close()
		scan := func(q string, args []any, into ...any) func() (any, error) {
			return func() (any, error) { return nil, db.QueryRow(q, args...).Scan(into...) }
		}
		exec := func(q string) func() (any, error) {
			return func() (any, error) {
				r, err := db.Exec(q)
				if err != nil {
					return nil, err
				}
				n, _ := r.RowsAffected()
				return n, nil
			}
		}
		var gotID uuid.UUID
		var n int
		var null sql.NullString
		var s string
		var gotAt time.Time
		for _, c := range []struct {
			name string
			do   func() (any, error)
			want any
			code string
		}{
			{"columns of different types", scan("SELECT one", nil, &gotID, &n), nil, ""},
			{"a NULL column", scan("SELECT nullable", nil, &null, &s), nil, ""},
			{"arguments", scan("SELECT at WHERE id = $1 OR id = $2", []any{"x", 1}, &gotAt), nil, ""},
			{"rows affected and a notice", exec("UPDATE t SET a = 1"), int64(3), ""},
			{"an unknown statement succeeds", exec("CREATE TABLE x ()"), int64(0), ""},
			{"a PostgreSQL error keeps its code", exec("DELETE FROM t"), nil, "23503"},
			{"another error", exec("DROP TABLE t"), nil, "XX000"},
			{"a transaction", func() (any, error) {
				tx, err := db.BeginTx(context.Background(), nil)
				must(t, err)
				return nil, tx.Commit()
			}, nil, ""},
			{"a prepared statement closes", func() (any, error) {
				st, err := db.Prepare("UPDATE t SET a = 1")
				must(t, err)
				return nil, st.Close()
			}, nil, ""},
		} {
			t.Run(fmt.Sprintf("%s: %s", mode, c.name), func(t *testing.T) {
				got, err := c.do()
				var pg *pgconn.PgError
				if c.code != "" {
					if !errors.As(err, &pg) || pg.Code != c.code {
						t.Fatalf("error = %v, want code %s", err, c.code)
					}
					return
				}
				if err != nil || got != c.want {
					t.Fatalf("got %v, %v; want %v", got, err, c.want)
				}
			})
		}
		t.Run(fmt.Sprintf("%s: values arrive", mode), func(t *testing.T) {
			if gotID != id || n != 7 || null.Valid || s != "x" || !gotAt.Equal(at) || len(notices) != 1 || notices[0] != "three rows" {
				t.Fatalf("got %v %v %v %q %v %v", gotID, n, null, s, gotAt, notices)
			}
		})
	}
}
