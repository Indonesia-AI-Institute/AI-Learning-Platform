package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// recordingUsers captures what ChangeStatus was asked to write; any other
// repository call panics, so a test that strays off this path says so.
type recordingUsers struct {
	repository.UserRepository
	gotBy *uuid.UUID
	user  model.User
}

func (u *recordingUsers) ChangeStatus(
	_ context.Context, id uuid.UUID, _ []model.UserStatus, to model.UserStatus, by uuid.UUID,
) (*model.User, error) {
	u.gotBy = &by
	u.user = model.User{ID: id, Status: to, Role: model.RoleStudent}
	return &u.user, nil
}

// Every status change goes through its own entry point and records the
// acting admin, so it is attributable; a refused change (suspending
// yourself, or a teacher who still owns classes, PRD R-3) records nothing.
func TestStatusTransitions(t *testing.T) {
	type act = func(*UserAdminService, context.Context, *model.User, uuid.UUID) (*model.User, error)
	cases := []struct {
		name       string
		call       act
		self       bool
		ownsClass  bool
		wantStatus model.UserStatus
		wantErr    []string // parts of a ConflictError's message; nil for success
	}{
		{"approve", (*UserAdminService).Approve, false, false, model.StatusActive, nil},
		{"reject", (*UserAdminService).Reject, false, false, model.StatusRejected, nil},
		{"suspend", (*UserAdminService).Suspend, false, false, model.StatusSuspended, nil},
		{"reactivate", (*UserAdminService).Reactivate, false, false, model.StatusActive, nil},
		{"suspend yourself", (*UserAdminService).Suspend, true, false, "", []string{}},
		{"suspend a teacher who owns classes", (*UserAdminService).Suspend, false, true, "", []string{"2 classes", "Reassign"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			admin := activeAdmin()
			target := uuid.New()
			if c.self {
				target = admin.ID
			}
			rec := &recordingUsers{}
			var repo repository.UserRepository = rec
			if c.ownsClass {
				repo = ownsClassesUsers{}
			}
			u, err := c.call(NewUserAdminService(repo, nil, nil, nil), context.Background(), admin, target)
			if c.wantErr != nil {
				if err == nil {
					t.Fatal("expected the change to be refused")
				}
				if len(c.wantErr) > 0 {
					msg := conflict(t, err)
					for _, part := range c.wantErr {
						if !strings.Contains(msg, part) {
							t.Fatalf("message %q lacks %q", msg, part)
						}
					}
				}
				if rec.gotBy != nil {
					t.Fatalf("a refused change must not be recorded, got %v", rec.gotBy)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if rec.gotBy == nil || *rec.gotBy != admin.ID {
				t.Errorf("acting admin %v not recorded, got %v", admin.ID, rec.gotBy)
			}
			if u == nil || u.ID != target || u.Status != c.wantStatus {
				t.Errorf("wrong user or status written: %+v", u)
			}
		})
	}
}

// aggregateUsers serves a fixed user list and records every request for
// the admin-table aggregates, so a test can tell one batched lookup from
// one lookup per user. Any other repository call panics on the embedded
// nil interface, which keeps a straying test honest.
type aggregateUsers struct {
	repository.UserRepository
	users  []model.User
	data   map[uuid.UUID]repository.AdminRowData
	asked  [][]uuid.UUID
	filter repository.UserFilter
}

func (u *aggregateUsers) List(_ context.Context, f repository.UserFilter, _, _ int) ([]model.User, error) {
	u.filter = f
	return u.users, nil
}

func (u *aggregateUsers) AdminRows(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]repository.AdminRowData, error) {
	u.asked = append(u.asked, ids)
	out := make(map[uuid.UUID]repository.AdminRowData, len(ids))
	for _, id := range ids {
		if d, ok := u.data[id]; ok {
			out[id] = d
		}
	}
	return out, nil
}

// The users table shows a teacher's class count and a student's class
// names, each at its zero value for the other role; last_active is null
// without activity, never a zero time; empty class names serialise as []
// (a JSON null where the web app expects an array is a real bug source),
// and the auth contract's fields stay inlined.
func TestAdminUserRowsColumns(t *testing.T) {
	seen := time.Date(2026, 11, 30, 9, 15, 0, 0, time.UTC)
	cases := []struct {
		name      string
		role      model.UserRole
		data      *repository.AdminRowData
		wantCount int
		wantNames []string
		wantSeen  *time.Time
		wantJSON  []string
	}{
		{"teacher with classes", model.RoleTeacher, &repository.AdminRowData{ClassCount: 3}, 3, []string{}, nil,
			[]string{`"class_count":3`, `"class_names":[]`}},
		{"student in classes", model.RoleStudent, &repository.AdminRowData{ClassNames: []string{"VII-A", "VII-B"}}, 0, []string{"VII-A", "VII-B"}, nil,
			[]string{`"class_names":["VII-A","VII-B"]`}},
		{"student last active", model.RoleStudent, &repository.AdminRowData{LastActive: &seen}, 0, []string{}, &seen, nil},
		{"admin with no data", model.RoleAdmin, nil, 0, []string{}, nil,
			[]string{`"class_names":[]`, `"last_active":null`, `"must_change_password":false`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := model.User{ID: uuid.New(), Role: c.role, Status: model.StatusActive}
			repo := &aggregateUsers{users: []model.User{u}, data: map[uuid.UUID]repository.AdminRowData{}}
			if c.data != nil {
				repo.data[u.ID] = *c.data
			}
			rows, err := NewUserAdminService(repo, nil, nil, nil).ListRows(context.Background(), repository.UserFilter{}, 0, 50)
			if err != nil || len(rows) != 1 {
				t.Fatalf("rows %v err %v", rows, err)
			}
			r := rows[0]
			if r.ID != u.ID || r.ClassCount != c.wantCount || r.ClassNames == nil || strings.Join(r.ClassNames, ",") != strings.Join(c.wantNames, ",") {
				t.Fatalf("row %+v", r)
			}
			if (r.LastActive == nil) != (c.wantSeen == nil) || (c.wantSeen != nil && !r.LastActive.Time.Equal(*c.wantSeen)) {
				t.Fatalf("last_active %v, want %v", r.LastActive, c.wantSeen)
			}
			body, _ := json.Marshal(rows)
			for _, want := range c.wantJSON {
				if !strings.Contains(string(body), want) {
					t.Errorf("expected %s in %s", want, body)
				}
			}
		})
	}
}

// The aggregates are fetched for the whole page in one lookup, in the
// listed order, however many users it holds. An empty page's lookup has no
// ids, which the repository answers without a query (Postgres rejects
// "IN ()", see TestAdminUserRowsForNoIDsIssuesNoQuery).
func TestAdminUserRowsFetchAggregatesInOneBatch(t *testing.T) {
	cases := []struct {
		name        string
		users       int
		wantLookups int
	}{
		{"empty page", 0, 1},
		{"one user", 1, 1},
		{"ten users", 10, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &aggregateUsers{data: map[uuid.UUID]repository.AdminRowData{}}
			for range c.users {
				repo.users = append(repo.users, model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive})
			}
			rows, err := NewUserAdminService(repo, nil, nil, nil).ListRows(context.Background(), repository.UserFilter{}, 0, 50)
			if err != nil || len(rows) != c.users {
				t.Fatalf("%d rows, err %v", len(rows), err)
			}
			if len(repo.asked) != c.wantLookups || len(repo.asked[0]) != c.users {
				t.Fatalf("lookups %v", repo.asked)
			}
			for i := range rows {
				if rows[i].ID != repo.users[i].ID {
					t.Fatalf("row %d is not the listed user", i)
				}
			}
		})
	}
}

// detailUsers serves users by id and their admin-table aggregates. Get
// answers nil for an id it does not hold, as the repository does for a
// row that is not there. Any other repository call panics on the embedded
// nil interface, which keeps a straying test honest.
type detailUsers struct {
	repository.UserRepository
	byID map[uuid.UUID]*model.User
	data map[uuid.UUID]repository.AdminRowData
}

func (u *detailUsers) Get(_ context.Context, id uuid.UUID) (*model.User, error) {
	return u.byID[id], nil
}

func (u *detailUsers) AdminRows(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]repository.AdminRowData, error) {
	out := make(map[uuid.UUID]repository.AdminRowData, len(ids))
	for _, id := range ids {
		if d, ok := u.data[id]; ok {
			out[id] = d
		}
	}
	return out, nil
}

// fakeRollup stands in for AnalyticsService: the detail screen only needs
// the session and prompt totals it already computes for /analytics/me.
type fakeRollup struct {
	asked    []uuid.UUID
	sessions int64
	prompts  int64
}

func (r *fakeRollup) ForUser(_ context.Context, id uuid.UUID) (*model.AnalyticsResponse, error) {
	r.asked = append(r.asked, id)
	return &model.AnalyticsResponse{TotalSessions: r.sessions, TotalPrompts: r.prompts}, nil
}

// detailService is a UserAdminService over one user, with that user's
// aggregates and the admin who last changed their status, if any.
func detailService(users []*model.User, data map[uuid.UUID]repository.AdminRowData, roll *fakeRollup) *UserAdminService {
	repo := &detailUsers{byID: map[uuid.UUID]*model.User{}, data: data}
	for _, u := range users {
		repo.byID[u.ID] = u
	}
	return NewUserAdminService(repo, nil, roll, &fakeInsights{})
}

// fakeInsights is the admin insights repository for the user detail: a
// student's attempt, chats and role data. Anything else panics.
type fakeInsights struct {
	repository.AdminInsightsRepository
	attempt *model.LiteracyAttempt
	chats   []repository.UserChatRow
	data    repository.RoleData
}

func (f *fakeInsights) UserAttempt(context.Context, uuid.UUID) (*model.LiteracyAttempt, error) {
	return f.attempt, nil
}

func (f *fakeInsights) UserChats(_ context.Context, _ uuid.UUID, limit int) ([]repository.UserChatRow, error) {
	return f.chats[:min(limit, len(f.chats))], nil
}

func (f *fakeInsights) RoleData(context.Context, uuid.UUID) (repository.RoleData, error) {
	return f.data, nil
}

func student(id uuid.UUID) *model.User {
	return &model.User{ID: id, FullName: "Siti", Email: "siti@example.id",
		Role: model.RoleStudent, Status: model.StatusActive}
}

// The detail is the account, the users table's class columns, the status
// audit and the activity rollup, each read from the one place that owns
// it. An unknown or soft-deleted account is not found (a ValueError, 404).
// The audit is null when never changed; a missing acting admin leaves the
// name null without failing; a soft-deleted one keeps their name.
// A student with no attempt reads "not_taken", with no recent chats.
func TestAdminUserDetail(t *testing.T) {
	changed := time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)
	type world struct {
		users  []*model.User
		data   map[uuid.UUID]repository.AdminRowData
		target uuid.UUID
	}
	actingAdmin := func(deleted bool) *model.User {
		return &model.User{ID: uuid.New(), FullName: "Pak Budi", Role: model.RoleAdmin, Status: model.StatusActive, IsDeleted: deleted}
	}
	changedBy := func(by uuid.UUID) *model.User {
		u := student(uuid.New())
		u.StatusChangedBy, u.StatusChangedAt = &by, &changed
		return u
	}
	cases := []struct {
		name         string
		setup        func() world
		wantNotFound bool
		wantByName   *string
		wantChanged  bool
		wantNames    []string
		wantJSON     []string
	}{
		{name: "unknown id", setup: func() world { return world{target: uuid.New()} }, wantNotFound: true},
		{name: "soft-deleted account", setup: func() world {
			u := student(uuid.New())
			u.IsDeleted = true
			return world{users: []*model.User{u}, target: u.ID}
		}, wantNotFound: true},
		{name: "account, classes, audit and activity", setup: func() world {
			a := actingAdmin(false)
			u := changedBy(a.ID)
			return world{[]*model.User{u, a}, map[uuid.UUID]repository.AdminRowData{u.ID: {ClassNames: []string{"VII-A"}}}, u.ID}
		}, wantByName: strp("Pak Budi"), wantChanged: true, wantNames: []string{"VII-A"}},
		{name: "never changed", setup: func() world {
			u := student(uuid.New())
			return world{users: []*model.User{u}, target: u.ID}
		}, wantNames: []string{}, wantJSON: []string{`"status_changed_at":null`, `"status_changed_by_name":null`, `"class_names":[]`}},
		{name: "acting admin missing", setup: func() world {
			u := changedBy(uuid.New())
			return world{users: []*model.User{u}, target: u.ID}
		}, wantChanged: true, wantNames: []string{}},
		{name: "acting admin soft-deleted keeps the name", setup: func() world {
			a := actingAdmin(true)
			u := changedBy(a.ID)
			return world{users: []*model.User{u, a}, target: u.ID}
		}, wantByName: strp("Pak Budi"), wantChanged: true, wantNames: []string{}},
		{name: "literacy not taken, no chats", setup: func() world {
			u := student(uuid.New())
			return world{users: []*model.User{u}, target: u.ID}
		}, wantNames: []string{}, wantJSON: []string{`"literacy":{"status":"not_taken","score":null`, `"recent_chats":[]`}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := c.setup()
			roll := &fakeRollup{sessions: 7, prompts: 42}
			d, err := detailService(w.users, w.data, roll).Detail(context.Background(), activeAdmin(), w.target)
			if c.wantNotFound {
				if _, ok := IsValueError(err); !ok || d != nil {
					t.Fatalf("got %+v, %T %v; want a ValueError and no record", d, err, err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if d.ID != w.target || d.Status != "active" || strings.Join(d.ClassNames, ",") != strings.Join(c.wantNames, ",") {
				t.Errorf("account %+v, class names %#v", d.UserResponse, d.ClassNames)
			}
			if (d.StatusChangedByName == nil) != (c.wantByName == nil) || (c.wantByName != nil && *d.StatusChangedByName != *c.wantByName) {
				t.Errorf("acting admin name %v, want %v", d.StatusChangedByName, c.wantByName)
			}
			if (d.StatusChangedAt != nil) != c.wantChanged || (c.wantChanged && !d.StatusChangedAt.Time.Equal(changed)) {
				t.Errorf("status_changed_at %v", d.StatusChangedAt)
			}
			if d.TotalSessions != 7 || d.TotalPrompts != 42 || len(roll.asked) != 1 || roll.asked[0] != w.target {
				t.Errorf("rollup %d/%d asked %v", d.TotalSessions, d.TotalPrompts, roll.asked)
			}
			body, _ := json.Marshal(d)
			for _, want := range c.wantJSON {
				if !strings.Contains(string(body), want) {
					t.Errorf("expected %s in %s", want, body)
				}
			}
		})
	}
}

// roleUsers is a UserRepository for role changes: it records every
// ChangeRole call and answers with the error (or the user) the real
// repository would. Update fails the test outright — a role change that
// is refused must be refused *before* anything is written, and a guard
// that writes first is not a guard. Any other repository call panics on
// the embedded nil interface, which keeps a straying test honest.
type roleUsers struct {
	repository.UserRepository
	t     *testing.T
	err   error
	calls []roleCall
	user  model.User
}

// roleCall is one ChangeRole request: which account, which new role, and
// which admin asked for it.
type roleCall struct {
	id uuid.UUID
	to model.UserRole
	by uuid.UUID
}

func (u *roleUsers) ChangeRole(
	_ context.Context, id uuid.UUID, to model.UserRole, by uuid.UUID,
) (*model.User, error) {
	u.calls = append(u.calls, roleCall{id: id, to: to, by: by})
	if u.err != nil {
		return nil, u.err
	}
	u.user = model.User{ID: id, Role: to, Status: model.StatusActive}
	return &u.user, nil
}

func (u *roleUsers) Update(_ context.Context, _ *model.User, fields map[string]any) error {
	u.t.Fatalf("a role change must never go through the unguarded Update, got %v", fields)
	return nil
}

// activeAdmin is the admin performing the change; the route is admin-only
// and the auth middleware re-reads the user, so they are active.
func activeAdmin() *model.User {
	return &model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive}
}

// conflict asserts the error is the one the handler answers 409 with, and
// returns its message so a test can check it explains the refusal.
func conflict(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("expected the role change to be refused")
	}
	var c *ConflictError
	if !errors.As(err, &c) {
		t.Fatalf("expected a ConflictError the handler maps to 409, got %T: %v", err, err)
	}
	return c.Msg
}

// A role change is refused, as a 409 that says why, for the last active
// admin, for yourself (before the repository is asked), for a teacher who
// owns classes and for a student with enrollments. An unknown user is a
// 404. A user with no data of their old role changes role, with the
// acting admin handed to the repository; re-sending the current role,
// even your own, is a no-op, not a conflict.
func TestChangeRole(t *testing.T) {
	cases := []struct {
		name         string
		repoErr      error
		self         bool
		to           model.UserRole
		wantMsg      string // part of a ConflictError's message
		wantNotFound bool
		wantCalls    int // -1: not checked
	}{
		{"last active admin", repository.ErrLastAdmin, false, model.RoleTeacher, "last active admin", false, 1},
		{"demoting yourself", nil, true, model.RoleStudent, "your own account", false, 0},
		{"teacher who owns classes", &repository.RoleDataError{Kind: repository.RoleDataClasses, N: 3}, false, model.RoleStudent, "3 classes", false, 1},
		{"student with enrollments", &repository.RoleDataError{Kind: repository.RoleDataEnrollments, N: 2}, false, model.RoleTeacher, "2 classes", false, 1},
		{"unknown user", repository.ErrUserNotFound, false, model.RoleTeacher, "", true, 1},
		{"no data of the old role", nil, false, model.RoleTeacher, "", false, 1},
		{"same role again", nil, false, model.RoleStudent, "", false, -1},
		{"your own current role", nil, true, model.RoleAdmin, "", false, -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			admin := activeAdmin()
			target := uuid.New()
			if c.self {
				target = admin.ID
			}
			repo := &roleUsers{t: t, err: c.repoErr}
			u, err := NewUserAdminService(repo, nil, nil, nil).ChangeRole(context.Background(), admin, target, c.to)
			if c.wantCalls >= 0 && len(repo.calls) != c.wantCalls {
				t.Fatalf("repository calls %v, want %d", repo.calls, c.wantCalls)
			}
			switch {
			case c.wantMsg != "":
				if msg := conflict(t, err); !strings.Contains(msg, c.wantMsg) || u != nil {
					t.Fatalf("message %q, user %+v", msg, u)
				}
			case c.wantNotFound:
				if _, ok := IsValueError(err); !ok {
					t.Fatalf("got %T %v, want a ValueError", err, err)
				}
			default:
				if err != nil || u == nil || u.ID != target || u.Role != c.to {
					t.Fatalf("user %+v err %v", u, err)
				}
				if c.wantCalls == 1 {
					if got := repo.calls[0]; got.id != target || got.to != c.to || got.by != admin.ID {
						t.Fatalf("call %+v", got)
					}
				}
			}
		})
	}
}

// ownsClassesUsers refuses a status change the way the repository does for
// a teacher who still owns classes.
type ownsClassesUsers struct{ repository.UserRepository }

func (ownsClassesUsers) ChangeStatus(context.Context, uuid.UUID, []model.UserStatus, model.UserStatus, uuid.UUID) (*model.User, error) {
	return nil, &repository.OwnsClassesError{N: 2}
}
