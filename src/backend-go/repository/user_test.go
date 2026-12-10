package repository

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// Postgres rejects "IN ()", so the aggregates for an empty page must be
// answered without touching the database at all. A repository built on a
// nil *gorm.DB proves it: any query would panic.
func TestAdminUserRowsForNoIDsIssuesNoQuery(t *testing.T) {
	repo := NewUserRepository(nil)

	cases := []struct {
		name string
		ids  []uuid.UUID
	}{
		{"nil", nil},
		{"empty", []uuid.UUID{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, err := repo.AdminRows(context.Background(), c.ids)
			if err != nil || len(out) != 0 {
				t.Fatalf("got %v, %v; want an empty map", out, err)
			}
		})
	}
}

// A role change is guarded by what the *old* role owns and what the *new*
// role may own, so the decision is a small pure function and every role
// pair is pinned here. Getting one cell wrong is how classes end up owned
// by a student or the platform ends up with no admin, and neither shows
// up in a happy-path test.
func TestRoleChangePlan(t *testing.T) {
	const (
		student = model.RoleStudent
		teacher = model.RoleTeacher
		admin   = model.RoleAdmin
	)
	cases := []struct {
		cur    model.UserRole
		status model.UserStatus
		to     model.UserRole
		want   rolePlan
	}{
		// The same role writes nothing, so nothing needs checking.
		{student, model.StatusActive, student, rolePlan{noop: true}},
		{teacher, model.StatusActive, teacher, rolePlan{noop: true}},
		{admin, model.StatusActive, admin, rolePlan{noop: true}},

		// Leaving STUDENT: only a student holds enrollments.
		{student, model.StatusActive, teacher, rolePlan{enrollments: true}},
		{student, model.StatusActive, admin, rolePlan{enrollments: true}},
		{student, model.StatusPending, teacher, rolePlan{enrollments: true}},

		// Becoming STUDENT: a student cannot own classes. An admin
		// leaving an active admin seat is also the last-admin case.
		{teacher, model.StatusActive, student, rolePlan{classes: true}},
		{admin, model.StatusActive, student, rolePlan{classes: true, lastAdmin: true}},

		// Teacher to admin keeps every class manageable: an admin
		// manages all of them (User.ManagesClasses, TeacherScope), so
		// nothing is orphaned and nothing needs counting.
		{teacher, model.StatusActive, admin, rolePlan{}},
		// Admin to teacher keeps the classes they own, but must not
		// take the last active admin out of the role.
		{admin, model.StatusActive, teacher, rolePlan{lastAdmin: true}},
		// Only an ACTIVE admin holds a seat; a pending or suspended one
		// is already not approving anything, exactly as ChangeStatus
		// counts it.
		{admin, model.StatusPending, teacher, rolePlan{}},
		{admin, model.StatusSuspended, student, rolePlan{classes: true}},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s %s to %s", c.status, c.cur, c.to), func(t *testing.T) {
			if got := planRoleChange(c.cur, c.status, c.to); got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}
