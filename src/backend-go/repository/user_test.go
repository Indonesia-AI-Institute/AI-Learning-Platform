package repository

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// Postgres rejects "IN ()", so the aggregates for an empty page must be
// answered without touching the database at all. A repository built on a
// nil *gorm.DB proves it: any query would panic.
func TestAdminUserRowsForNoIDsIssuesNoQuery(t *testing.T) {
	repo := NewUserRepository(nil)

	for _, ids := range [][]uuid.UUID{nil, {}} {
		out, err := repo.AdminRows(context.Background(), ids)
		if err != nil {
			t.Fatalf("ids %v: %v", ids, err)
		}
		if len(out) != 0 {
			t.Errorf("ids %v: expected an empty map, got %v", ids, out)
		}
	}
}

// A role change is guarded by what the *old* role owns and what the *new*
// role may own, so the decision is a small pure function and every role
// pair is pinned here. Getting one cell wrong is how courses end up owned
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

		// Becoming STUDENT: a student cannot own courses. An admin
		// leaving an active admin seat is also the last-admin case.
		{teacher, model.StatusActive, student, rolePlan{courses: true}},
		{admin, model.StatusActive, student, rolePlan{courses: true, lastAdmin: true}},

		// Teacher to admin keeps every course manageable: an admin
		// manages all of them (User.ManagesCourses, TeacherScope), so
		// nothing is orphaned and nothing needs counting.
		{teacher, model.StatusActive, admin, rolePlan{}},
		// Admin to teacher keeps the courses they own, but must not
		// take the last active admin out of the role.
		{admin, model.StatusActive, teacher, rolePlan{lastAdmin: true}},
		// Only an ACTIVE admin holds a seat; a pending or suspended one
		// is already not approving anything, exactly as ChangeStatus
		// counts it.
		{admin, model.StatusPending, teacher, rolePlan{}},
		{admin, model.StatusSuspended, student, rolePlan{courses: true}},
	}
	for _, c := range cases {
		got := planRoleChange(c.cur, c.status, c.to)
		if got != c.want {
			t.Errorf("%s/%s -> %s: got %+v, want %+v", c.cur, c.status, c.to, got, c.want)
		}
	}
}
