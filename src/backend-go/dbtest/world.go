package dbtest

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"reflect"
	"strings"
	"sync"
	"testing"

	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// World is a mocked database for code above the repositories, whose tests
// care about what comes back and not about each statement: like Server, it
// answers a statement by the first step of its kind it matches (Q for what
// returns rows, X for a write; its arguments too, when the step has them),
// in any order and any number of times. One that matches none succeeds: a
// query without rows, a write that changed one.
type World struct {
	DB *gorm.DB

	mu     sync.Mutex
	steps  []Step
	sent   []string
	failAt int // the statement (from 1) that answers ErrDB
}

// NewWorld opens a World.
func NewWorld(steps ...Step) *World {
	w := &World{steps: append([]Step{}, steps...)}
	w.DB, _ = gorm.Open(postgres.New(postgres.Config{Conn: sql.OpenDB(connector{w: w})}), &gorm.Config{
		NowFunc:        now,
		Logger:         logger.Discard,
		TranslateError: true,
	}) // cannot fail: nothing is sent, and the pool is ours
	return w
}

// Once makes a World's step answer one statement only.
func (s Step) Once() Step { s.once = true; return s }

// Sent counts the statements that match sql so far.
func (w *World) Sent(sql string) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	n := 0
	for _, s := range w.sent {
		if Match(sql, s) == nil {
			n++
		}
	}
	return n
}

// Log is every statement so far, in order.
func (w *World) Log() []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]string{}, w.sent...)
}

// Sweep runs call on a World with steps, where it must succeed, and then
// once for each statement that run sent, with that one failing: call must
// report the failure. A statement that matches one of logged is only
// logged when it fails, so there call must still succeed.
func Sweep(t testing.TB, steps []Step, call func(db *gorm.DB) error, logged ...string) {
	t.Helper()
	w := NewWorld(steps...)
	if err := call(w.DB); err != nil {
		t.Fatalf("got %v after\n%s", err, strings.Join(w.Log(), "\n"))
	}
	for i, stmt := range w.Log() {
		survives := false
		for _, l := range logged {
			survives = survives || Match(l, stmt) == nil
		}
		f := NewWorld(steps...)
		f.failAt = i + 1
		if err := call(f.DB); (err == nil) != survives {
			t.Errorf("statement %d fails, and the call answers %v:\n%s", i+1, err, stmt)
		}
	}
}

// answer is what the world says to one statement.
func (w *World) answer(k kind, stmt string, args []driver.NamedValue) (Step, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.sent = append(w.sent, stmt)
	if len(w.sent) == w.failAt {
		return Step{}, ErrDB
	}
	for i, s := range w.steps {
		if s.kind != k || Match(s.String(), stmt) != nil || !s.takes(args) {
			continue
		}
		if s.once {
			w.steps = append(append([]Step{}, w.steps[:i]...), w.steps[i+1:]...)
		}
		return s, s.err
	}
	return Step{n: 1}, nil
}

func (s Step) takes(args []driver.NamedValue) bool {
	if s.args == nil {
		return true
	}
	if len(s.args) != len(args) {
		return false
	}
	for i, a := range s.args {
		if a != Any && !reflect.DeepEqual(value(a), value(args[i].Value)) {
			return false
		}
	}
	return true
}

// The driver under a World: the parts of it database/sql calls.
type (
	connector struct {
		driver.Connector
		w *World
	}
	conn struct {
		driver.Conn
		w *World
	}
	tx   struct{ w *World }
	rows struct {
		cols []string
		left []Row
	}
)

func (c connector) Connect(context.Context) (driver.Conn, error) { return conn{w: c.w}, nil }

func (c conn) Close() error { return nil }

// CheckNamedValue takes every argument as it is.
func (c conn) CheckNamedValue(*driver.NamedValue) error { return nil }

func (c conn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	_, err := c.w.answer(begin, "BEGIN", nil)
	return tx{c.w}, err
}

func (t tx) Commit() error   { _, err := t.w.answer(commit, "COMMIT", nil); return err }
func (t tx) Rollback() error { return nil }

func (c conn) ExecContext(_ context.Context, stmt string, args []driver.NamedValue) (driver.Result, error) {
	s, err := c.w.answer(exec, stmt, args)
	return driver.RowsAffected(s.n), err
}

func (c conn) QueryContext(_ context.Context, stmt string, args []driver.NamedValue) (driver.Rows, error) {
	s, err := c.w.answer(query, stmt, args)
	if err != nil {
		return nil, err
	}
	cols := columns(s.rows)
	if len(cols) == 0 {
		cols = []string{"none"}
	}
	return &rows{cols: cols, left: s.rows}, nil
}

func (r *rows) Columns() []string { return r.cols }
func (r *rows) Close() error      { return nil }

func (r *rows) Next(dest []driver.Value) error {
	if len(r.left) == 0 {
		return io.EOF
	}
	for i, c := range r.cols {
		dest[i] = value(r.left[0][c])
	}
	r.left = r.left[1:]
	return nil
}
