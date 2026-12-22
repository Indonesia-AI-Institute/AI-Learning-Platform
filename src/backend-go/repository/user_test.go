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

// A role change is guarded by the PRD's role lock (p.4: the role "cannot
// change after the user has data in a class", WP-17) and by the last-admin
// rule, so the decision is a small pure function and every role pair is
// pinned here.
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

		// Every real change is under the role lock.
		{student, model.StatusActive, teacher, rolePlan{data: true}},
		{student, model.StatusActive, admin, rolePlan{data: true}},
		{student, model.StatusPending, teacher, rolePlan{data: true}},
		{teacher, model.StatusActive, student, rolePlan{data: true}},
		// Teacher to admin too (D-043): the classes are reassigned first.
		{teacher, model.StatusActive, admin, rolePlan{data: true}},

		// An admin leaving an active admin seat is also the last-admin
		// case; only an ACTIVE admin holds a seat, exactly as
		// ChangeStatus counts it.
		{admin, model.StatusActive, student, rolePlan{data: true, lastAdmin: true}},
		{admin, model.StatusActive, teacher, rolePlan{data: true, lastAdmin: true}},
		{admin, model.StatusPending, teacher, rolePlan{data: true}},
		{admin, model.StatusSuspended, student, rolePlan{data: true}},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s %s to %s", c.status, c.cur, c.to), func(t *testing.T) {
			if got := planRoleChange(c.cur, c.status, c.to); got != c.want {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// TestRoleDataBlock: the role lock reports owned classes first, then
// enrollments, then chats; no data, no refusal.
func TestRoleDataBlock(t *testing.T) {
	cases := []struct {
		name string
		data RoleData
		want *RoleDataError
	}{
		{"no data", RoleData{}, nil},
		{"owns classes", RoleData{OwnedClasses: 2, Enrollments: 1}, &RoleDataError{Kind: RoleDataClasses, N: 2}},
		{"enrolled", RoleData{Enrollments: 3, ChatClasses: 1}, &RoleDataError{Kind: RoleDataEnrollments, N: 3}},
		{"chats only (removed from the class)", RoleData{ChatClasses: 1}, &RoleDataError{Kind: RoleDataChats, N: 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := c.data.Block()
			if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
				t.Fatalf("Block() = %+v, want %+v", got, c.want)
			}
		})
	}
}
