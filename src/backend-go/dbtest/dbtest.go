// Package dbtest opens a GORM handle on a mocked PostgreSQL (go-sqlmock,
// WP-20) for table-driven tests: a case lists the statements it expects, in
// order, and Faults derives one failing variant per statement. It compares
// SQL text and arguments and never runs the SQL; the tests on
// POSTGRES_TEST_URL do that. Only tests import it.
package dbtest

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// ErrDB is the failure Faults puts on a statement.
var ErrDB = errors.New("database failure")

// ErrDuplicate and ErrForeignKey are what PostgreSQL answers when a unique
// index or a foreign key refuses a write; GORM translates them.
var (
	ErrDuplicate  error = &pgconn.PgError{Code: "23505"}
	ErrForeignKey error = &pgconn.PgError{Code: "23503"}
)

// Any matches every argument in With.
var Any = sqlmock.AnyArg()

// Row is one result row by column name.
type Row map[string]any

type kind int

const (
	query kind = iota
	exec
	begin
	commit
	rollback
)

// Step is one expected call to the database.
type Step struct {
	kind   kind
	sql    string
	rows   []Row
	n      int64
	args   []any
	err    error
	notice string
	once   bool
}

// Q expects a statement that returns rows. In sql, "…" stands for any text.
func Q(sql string, rows ...Row) Step { return Step{kind: query, sql: sql, rows: rows} }

// X expects a statement that changes n rows.
func X(sql string, n int64) Step { return Step{kind: exec, sql: sql, n: n} }

// N expects a count.
func N(sql string, n int64) Step { return Q(sql, Row{"count": n}) }

// Begin, Commit and Rollback are the transaction's own calls.
func Begin() Step    { return Step{kind: begin} }
func Commit() Step   { return Step{kind: commit} }
func Rollback() Step { return Step{kind: rollback} }

// Committed is steps inside one committed transaction, as GORM also wraps a
// single write.
func Committed(steps ...Step) []Step {
	return append(append([]Step{Begin()}, steps...), Commit())
}

// Undone is steps inside a transaction that is rolled back.
func Undone(steps ...Step) []Step {
	return append(append([]Step{Begin()}, steps...), Rollback())
}

// Join puts step lists one after the other.
func Join(lists ...[]Step) []Step {
	var out []Step
	for _, l := range lists {
		out = append(out, l...)
	}
	return out
}

// With also checks the statement's arguments; Any skips one.
func (s Step) With(args ...any) Step { s.args = args; return s }

// Fails makes the step answer err.
func (s Step) Fails(err error) Step { s.err = err; return s }

func (s Step) String() string {
	switch s.kind {
	case begin:
		return "BEGIN"
	case commit:
		return "COMMIT"
	case rollback:
		return "ROLLBACK"
	}
	return s.sql
}

// Fault is a case's steps up to one that fails.
type Fault struct {
	Name  string
	Steps []Step
}

// Faults is one Fault per step that can fail: the steps before it, the step
// answering ErrDB, and the rollback when a transaction was open.
func Faults(steps []Step) []Fault {
	var out []Fault
	open := false
	for i, s := range steps {
		if s.kind == rollback {
			open = false
			continue
		}
		f := append(append([]Step{}, steps[:i]...), s.Fails(ErrDB))
		if open && s.kind != commit {
			f = append(f, Rollback())
		}
		out = append(out, Fault{Name: fmt.Sprintf("statement %d fails: %s", i+1, s), Steps: f})
		switch s.kind {
		case begin:
			open = true
		case commit:
			open = false
		}
	}
	return out
}

// Match reports whether actual holds expected's parts, split at "…", in
// order; runs of white space count as one space.
func Match(expected, actual string) error {
	rest := strings.Join(strings.Fields(actual), " ")
	for _, part := range strings.Split(expected, "…") {
		part = strings.Join(strings.Fields(part), " ")
		i := strings.Index(rest, part)
		if i < 0 {
			return fmt.Errorf("SQL has no %q in order:\n%s", part, actual)
		}
		rest = rest[i+len(part):]
	}
	return nil
}

// Open is a GORM handle, configured as utils.InitDB does, that expects
// exactly steps in this order. The test fails if a step is left over.
func Open(t testing.TB, steps ...Step) *gorm.DB {
	t.Helper()
	conn, mock, err := sqlmock.New(sqlmock.QueryMatcherOption(sqlmock.QueryMatcherFunc(Match)))
	must(t, err)
	for _, s := range steps {
		s.expect(mock)
	}
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}), &gorm.Config{
		NowFunc:        now,
		Logger:         logger.Discard,
		TranslateError: true,
	})
	must(t, err)
	t.Cleanup(func() {
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Error(err)
		}
		_ = conn.Close()
	})
	return db
}

func now() time.Time { return time.Now().UTC().Truncate(time.Microsecond) }

func must(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (s Step) expect(mock sqlmock.Sqlmock) {
	switch s.kind {
	case begin:
		mock.ExpectBegin().WillReturnError(s.err)
	case commit:
		mock.ExpectCommit().WillReturnError(s.err)
	case rollback:
		mock.ExpectRollback()
	case exec:
		e := mock.ExpectExec(s.sql).WillReturnResult(sqlmock.NewResult(0, s.n)).WillReturnError(s.err)
		if s.args != nil {
			e.WithArgs(values(s.args)...)
		}
	case query:
		e := mock.ExpectQuery(s.sql).WillReturnRows(rowsOf(s.rows)).WillReturnError(s.err)
		if s.args != nil {
			e.WithArgs(values(s.args)...)
		}
	}
}

// columns are the names the rows use, in order.
func columns(rows []Row) []string {
	set := map[string]bool{}
	for _, r := range rows {
		for c := range r {
			set[c] = true
		}
	}
	cols := make([]string, 0, len(set))
	for c := range set {
		cols = append(cols, c)
	}
	sort.Strings(cols)
	return cols
}

func rowsOf(rows []Row) *sqlmock.Rows {
	cols := columns(rows)
	out := sqlmock.NewRows(cols)
	for _, r := range rows {
		vals := make([]driver.Value, len(cols))
		for i, c := range cols {
			vals[i] = value(r[c])
		}
		out.AddRow(vals...)
	}
	return out
}

func values(args []any) []driver.Value {
	out := make([]driver.Value, len(args))
	for i, a := range args {
		out[i] = value(a)
	}
	return out
}

// value is v as a driver hands it over: pointers followed, named types as
// their basic kind, valuers (a UUID) by their value.
func value(v any) driver.Value {
	if _, ok := v.(sqlmock.Argument); ok {
		return v
	}
	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return nil
		}
		return value(rv.Elem().Interface())
	}
	if vr, ok := v.(driver.Valuer); ok {
		out, _ := vr.Value()
		return out
	}
	switch rv.Kind() {
	case reflect.String:
		return rv.String()
	case reflect.Int, reflect.Int32, reflect.Int64:
		return rv.Int()
	}
	return v
}
