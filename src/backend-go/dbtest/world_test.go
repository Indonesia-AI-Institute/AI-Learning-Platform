package dbtest

import (
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm"
)

// The first matching step answers, whatever the order; Once and With narrow
// it down; what matches nothing succeeds.
func TestWorld(t *testing.T) {
	w := NewWorld(
		Q("SELECT a FROM t", Row{"a": 1}).Once(),
		Q("SELECT a FROM t", Row{"a": 2}, Row{"a": 3}),
		Q("SELECT b FROM t WHERE c = $1 AND d = $2", Row{"b": 7}).With("x", Any),
		Q("SELECT b FROM t WHERE c = $1", Row{"b": 9}).With("x"),
		Q("SELECT b", Row{"b": 8}),
		X("UPDATE t", 5), X("DELETE", 0).Fails(ErrDuplicate),
	)
	read := func(sql string, args ...any) func() ([]int, error) {
		return func() ([]int, error) {
			var out []int
			err := w.DB.Raw(sql, args...).Scan(&out).Error
			return out, err
		}
	}
	write := func(sql string) func() ([]int, error) {
		return func() ([]int, error) { r := w.DB.Exec(sql); return []int{int(r.RowsAffected)}, r.Error }
	}
	for _, c := range []struct {
		name string
		do   func() ([]int, error)
		want []int
		err  error
	}{
		{"a step that answers once", read("SELECT a FROM t"), []int{1}, nil},
		{"then the next one, always", read("SELECT a FROM t"), []int{2, 3}, nil},
		{"always", read("SELECT a FROM t"), []int{2, 3}, nil},
		{"by its arguments", read("SELECT b FROM t WHERE c = ? AND d = ?", "x", 1), []int{7}, nil},
		{"another argument, another step", read("SELECT b FROM t WHERE c = ? AND d = ?", "y", 1), []int{8}, nil},
		{"a query nothing matches", read("SELECT z"), nil, nil},
		{"a write", write("UPDATE t SET a = 1"), []int{5}, nil},
		{"a write nothing matches", write("INSERT INTO t"), []int{1}, nil},
		{"a query that fails", func() ([]int, error) {
			var out []int
			return nil, NewWorld(Q("SELECT").Fails(ErrDB)).DB.Raw("SELECT a").Scan(&out).Error
		}, nil, ErrDB},
		{"a failure is translated as PostgreSQL's", func() ([]int, error) { return nil, w.DB.Delete(&note{ID: 1}).Error }, nil, gorm.ErrDuplicatedKey},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.do()
			if !errors.Is(err, c.err) || len(got) != len(c.want) {
				t.Fatalf("got %v, %v", got, err)
			}
			for i := range got {
				if got[i] != c.want[i] {
					t.Fatalf("got %v, want %v", got, c.want)
				}
			}
		})
	}
	if conn, _ := w.DB.DB(); conn.Close() != nil {
		t.Fatal("the pool did not close")
	}
	if n := w.Sent("SELECT a FROM t"); n != 3 {
		t.Fatalf("sent %d times, want 3", n)
	}
}

func TestSweep(t *testing.T) {
	ok := func(db *gorm.DB) error { return db.Exec("UPDATE t").Error }
	for _, c := range []struct {
		name   string
		steps  []Step
		call   func(db *gorm.DB) error
		logged []string
		runs   int    // the first, and one per statement
		want   string // reported
	}{
		{"every failure is reported", nil, func(db *gorm.DB) error {
			return db.Transaction(func(tx *gorm.DB) error { return ok(tx) })
		}, nil, 4, ""},
		{"the call fails by itself", nil, func(*gorm.DB) error { return ErrDB }, nil, 1, "got database failure after"},
		{"a failure goes unnoticed", nil, func(db *gorm.DB) error { ok(db); return nil }, nil, 2, "statement 1 fails, and the call answers <nil>"},
		{"one is only logged", nil, func(db *gorm.DB) error { db.Exec("INSERT INTO log"); return ok(db) }, []string{"INSERT INTO log"}, 3, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			runs := 0
			r := &recorder{TB: t}
			Sweep(r, c.steps, func(db *gorm.DB) error { runs++; return c.call(db) }, c.logged...)
			got := strings.Join(r.failed, "\n")
			if runs != c.runs || (got == "") != (c.want == "") || !strings.Contains(got, c.want) {
				t.Fatalf("ran %d times, want %d; reported %q, want %q", runs, c.runs, got, c.want)
			}
		})
	}
}
