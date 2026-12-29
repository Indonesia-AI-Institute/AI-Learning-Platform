package repository

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
)

// The repository tests on a mocked database (WP-20): each case lists the
// statements a method must send, the rows they answer and what the method
// makes of them.

var (
	bg = context.Background()
	at = time.Date(2026, 12, 7, 9, 0, 0, 0, time.UTC)
	u1 = uuid.MustParse("00000000-0000-0000-0000-000000000001")
	u2 = uuid.MustParse("00000000-0000-0000-0000-000000000002")
	u3 = uuid.MustParse("00000000-0000-0000-0000-000000000003")
	u4 = uuid.MustParse("00000000-0000-0000-0000-000000000004")
)

func ptr[T any](v T) *T { return &v }

type repoCase struct {
	name    string
	steps   []dbtest.Step
	call    func(db *gorm.DB) (any, error)
	want    any
	wantErr error
}

// runRepo runs each case, then once more per statement with that statement
// failing: the method must hand the failure back, and roll back what it had
// begun.
func runRepo(t *testing.T, cases []repoCase) {
	t.Helper()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := c.call(dbtest.Open(t, c.steps...))
			if !errors.Is(err, c.wantErr) {
				t.Fatalf("error = %v, want %v", err, c.wantErr)
			}
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("got  %+v\nwant %+v", got, c.want)
			}
		})
		if c.wantErr != nil {
			continue
		}
		for _, f := range dbtest.Faults(c.steps) {
			t.Run(c.name+"/"+f.Name, func(t *testing.T) {
				if _, err := c.call(dbtest.Open(t, f.Steps...)); !errors.Is(err, dbtest.ErrDB) {
					t.Fatalf("error = %v, want the database's", err)
				}
			})
		}
	}
}

// views is each element of a list as the part a case compares.
func views[T, V any](in []T, view func(T) V) []V {
	out := make([]V, len(in))
	for i, v := range in {
		out[i] = view(v)
	}
	return out
}
