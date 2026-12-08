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

// A privileged action on someone's account must be attributable, so the
// admin who performed it is handed to the repository to be stored.
func TestApproveRecordsTheActingAdmin(t *testing.T) {
	admin := &model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive}
	repo := &recordingUsers{}
	svc := NewUserAdminService(repo, nil, nil)

	if _, err := svc.Approve(context.Background(), admin, uuid.New()); err != nil {
		t.Fatalf("approve: %v", err)
	}
	if repo.gotBy == nil || *repo.gotBy != admin.ID {
		t.Fatalf("expected the acting admin %v to be recorded, got %v", admin.ID, repo.gotBy)
	}
}

// All four transitions go through the same change(), but each is a separate
// entry point: cover them all so none can be plumbed differently.
func TestEveryTransitionRecordsTheActingAdmin(t *testing.T) {
	ctx := context.Background()
	acts := map[string]struct {
		call func(*UserAdminService, context.Context, *model.User, uuid.UUID) (*model.User, error)
		to   model.UserStatus
	}{
		"approve":    {(*UserAdminService).Approve, model.StatusActive},
		"reject":     {(*UserAdminService).Reject, model.StatusRejected},
		"suspend":    {(*UserAdminService).Suspend, model.StatusSuspended},
		"reactivate": {(*UserAdminService).Reactivate, model.StatusActive},
	}
	for verb, act := range acts {
		t.Run(verb, func(t *testing.T) {
			admin := &model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive}
			target := uuid.New()
			repo := &recordingUsers{}
			svc := NewUserAdminService(repo, nil, nil)

			u, err := act.call(svc, ctx, admin, target)
			if err != nil {
				t.Fatalf("%s: %v", verb, err)
			}
			if repo.gotBy == nil || *repo.gotBy != admin.ID {
				t.Errorf("%s: expected the acting admin %v to be recorded, got %v", verb, admin.ID, repo.gotBy)
			}
			// The transition itself must still be the one asked for, and
			// the changed user must reach the caller unaltered.
			if u == nil || u.ID != target || u.Status != act.to {
				t.Errorf("%s: wrong user or target status written: %+v", verb, u)
			}
		})
	}
}

// An admin must not be able to approve away their own account, and no audit
// record should be written for a refused transition.
func TestSelfSuspendIsRefusedBeforeAnyWrite(t *testing.T) {
	admin := &model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive}
	repo := &recordingUsers{}
	svc := NewUserAdminService(repo, nil, nil)

	if _, err := svc.Suspend(context.Background(), admin, admin.ID); err == nil {
		t.Fatal("suspending your own account must be refused")
	}
	if repo.gotBy != nil {
		t.Fatalf("a refused transition must not be recorded, got %v", repo.gotBy)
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

// The table shows a teacher's class count and a student's class names.
// Each role gets the aggregate that means something for it, and the other
// one stays at its zero value rather than being invented.
func TestAdminUserRowsCarryTheClassColumns(t *testing.T) {
	teacher := model.User{ID: uuid.New(), Role: model.RoleTeacher, Status: model.StatusActive}
	student := model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	repo := &aggregateUsers{
		users: []model.User{teacher, student},
		data: map[uuid.UUID]repository.AdminRowData{
			teacher.ID: {ClassCount: 3},
			student.ID: {ClassNames: []string{"VII-A", "VII-B"}},
		},
	}
	svc := NewUserAdminService(repo, nil, nil)

	rows, err := svc.ListRows(context.Background(), repository.UserFilter{}, 0, 50)
	if err != nil {
		t.Fatalf("list rows: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected a row per user, got %d", len(rows))
	}
	// The wrapped UserResponse must still identify the user, in the order
	// the repository listed them.
	if rows[0].ID != teacher.ID || rows[1].ID != student.ID {
		t.Fatalf("rows are not the listed users in order: %v, %v", rows[0].ID, rows[1].ID)
	}
	if rows[0].ClassCount != 3 {
		t.Errorf("teacher: expected class_count 3, got %d", rows[0].ClassCount)
	}
	// Empty, not nil: the field serialises as [] for a client that indexes
	// into it (see TestAdminUserRowEmptyClassNamesSerialiseAsArray).
	if rows[0].ClassNames == nil || len(rows[0].ClassNames) != 0 {
		t.Errorf("teacher: expected no class names and a non-nil slice, got %#v", rows[0].ClassNames)
	}
	if len(rows[1].ClassNames) != 2 || rows[1].ClassNames[0] != "VII-A" || rows[1].ClassNames[1] != "VII-B" {
		t.Errorf("student: wrong class names: %#v", rows[1].ClassNames)
	}
	if rows[1].ClassCount != 0 {
		t.Errorf("student: expected class_count 0, got %d", rows[1].ClassCount)
	}
}

// last_active is null for an account that has never chatted, which is the
// normal case for teachers and admins; it must not become a zero time.
func TestAdminUserRowsLastActiveIsNullWithoutActivity(t *testing.T) {
	active := model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	quiet := model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive}
	seen := time.Date(2026, 11, 30, 9, 15, 0, 0, time.UTC)
	repo := &aggregateUsers{
		users: []model.User{active, quiet},
		data:  map[uuid.UUID]repository.AdminRowData{active.ID: {LastActive: &seen}},
	}
	svc := NewUserAdminService(repo, nil, nil)

	rows, err := svc.ListRows(context.Background(), repository.UserFilter{}, 0, 50)
	if err != nil {
		t.Fatalf("list rows: %v", err)
	}
	if rows[0].LastActive == nil || !rows[0].LastActive.Time.Equal(seen) {
		t.Errorf("expected last_active %v, got %v", seen, rows[0].LastActive)
	}
	if rows[1].LastActive != nil {
		t.Errorf("an account with no activity must have a null last_active, got %v", rows[1].LastActive)
	}
}

// The aggregates must be fetched for the whole page at once. A lookup per
// user would still pass every other test here while turning one page of
// the admin table into hundreds of queries.
func TestAdminUserRowsFetchAggregatesInOneBatch(t *testing.T) {
	const n = 10
	repo := &aggregateUsers{data: map[uuid.UUID]repository.AdminRowData{}}
	for i := 0; i < n; i++ {
		repo.users = append(repo.users, model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive})
	}
	svc := NewUserAdminService(repo, nil, nil)

	rows, err := svc.ListRows(context.Background(), repository.UserFilter{}, 0, 50)
	if err != nil {
		t.Fatalf("list rows: %v", err)
	}
	if len(rows) != n {
		t.Fatalf("expected %d rows, got %d", n, len(rows))
	}
	if len(repo.asked) != 1 {
		t.Fatalf("expected the aggregates to be fetched once for %d users, got %d lookups", n, len(repo.asked))
	}
	// One call, and it carried every user on the page: the count of
	// lookups does not grow with the number of users.
	if len(repo.asked[0]) != n {
		t.Errorf("expected all %d ids in the one lookup, got %d", n, len(repo.asked[0]))
	}
}

// An empty page must not ask the database for the aggregates of no users:
// Postgres rejects "IN ()", and there is nothing to look up anyway.
func TestAdminUserRowsWithNoUsersIsAnEmptyList(t *testing.T) {
	repo := &aggregateUsers{}
	svc := NewUserAdminService(repo, nil, nil)

	rows, err := svc.ListRows(context.Background(), repository.UserFilter{}, 0, 50)
	if err != nil {
		t.Fatalf("list rows: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("expected no rows, got %d", len(rows))
	}
}

// A JSON null where the web app expects an array is a real bug source, so
// the empty case must still serialise as [].
func TestAdminUserRowEmptyClassNamesSerialiseAsArray(t *testing.T) {
	u := model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive}
	repo := &aggregateUsers{users: []model.User{u}}
	svc := NewUserAdminService(repo, nil, nil)

	rows, err := svc.ListRows(context.Background(), repository.UserFilter{}, 0, 50)
	if err != nil {
		t.Fatalf("list rows: %v", err)
	}
	body, err := json.Marshal(rows)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(body), `"class_names":[]`) {
		t.Errorf("expected class_names to serialise as [], got %s", body)
	}
	if !strings.Contains(string(body), `"last_active":null`) {
		t.Errorf("expected a null last_active, got %s", body)
	}
	// The row is a user plus two columns: the auth contract's fields must
	// still be there, unnested.
	if !strings.Contains(string(body), `"must_change_password":false`) {
		t.Errorf("expected the UserResponse fields to be inlined, got %s", body)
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
	return NewUserAdminService(repo, nil, roll)
}

func student(id uuid.UUID) *model.User {
	return &model.User{ID: id, FullName: "Siti", Email: "siti@example.id",
		Role: model.RoleStudent, Status: model.StatusActive}
}

// An id nobody holds must be reported as not found, so the handler can
// answer 404. Returning a zero-valued record would show the admin an
// empty account that looks real.
func TestAdminUserDetailUnknownIDIsNotFound(t *testing.T) {
	svc := detailService(nil, nil, &fakeRollup{})

	d, err := svc.Detail(context.Background(), uuid.New())
	if err == nil {
		t.Fatalf("expected an unknown user to be refused, got %+v", d)
	}
	if _, ok := IsValueError(err); !ok {
		t.Fatalf("expected a ValueError the handler maps to 404, got %T: %v", err, err)
	}
	if d != nil {
		t.Errorf("expected no record alongside the error, got %+v", d)
	}
}

// A soft-deleted account is not visible anywhere else (List and
// ResetPassword both refuse it), so the detail screen must not resurrect
// it either.
func TestAdminUserDetailSoftDeletedIsNotFound(t *testing.T) {
	gone := student(uuid.New())
	gone.IsDeleted = true
	svc := detailService([]*model.User{gone}, nil, &fakeRollup{})

	if _, err := svc.Detail(context.Background(), gone.ID); err == nil {
		t.Fatal("expected a soft-deleted user to be reported as not found")
	}
}

// The detail is the account, the users table's class columns, the status
// audit and the activity rollup — each read from the one place that owns
// it, not recomputed here.
func TestAdminUserDetailComposesAccountClassesAndActivity(t *testing.T) {
	changed := time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)
	admin := &model.User{ID: uuid.New(), FullName: "Pak Budi", Role: model.RoleAdmin, Status: model.StatusActive}
	u := student(uuid.New())
	u.StatusChangedBy, u.StatusChangedAt = &admin.ID, &changed
	roll := &fakeRollup{sessions: 7, prompts: 42}
	svc := detailService([]*model.User{u, admin},
		map[uuid.UUID]repository.AdminRowData{u.ID: {ClassNames: []string{"VII-A"}}}, roll)

	d, err := svc.Detail(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	// The account comes from the wrapped UserResponse, unnested.
	if d.ID != u.ID || d.Email != u.Email || d.Status != "active" {
		t.Errorf("wrong account: %+v", d.UserResponse)
	}
	if len(d.ClassNames) != 1 || d.ClassNames[0] != "VII-A" {
		t.Errorf("wrong class names: %#v", d.ClassNames)
	}
	if d.StatusChangedAt == nil || !d.StatusChangedAt.Time.Equal(changed) {
		t.Errorf("expected status_changed_at %v, got %v", changed, d.StatusChangedAt)
	}
	// The admin is stored as an id; the screen shows a person's name.
	if d.StatusChangedByName == nil || *d.StatusChangedByName != "Pak Budi" {
		t.Errorf("expected the acting admin's name, got %v", d.StatusChangedByName)
	}
	if d.TotalSessions != 7 || d.TotalPrompts != 42 {
		t.Errorf("wrong activity rollup: %d sessions, %d prompts", d.TotalSessions, d.TotalPrompts)
	}
	// The rollup is the one AnalyticsService already computes for
	// /analytics/me, asked for this user and no one else.
	if len(roll.asked) != 1 || roll.asked[0] != u.ID {
		t.Errorf("expected the rollup to be fetched once for %v, got %v", u.ID, roll.asked)
	}
}

// Every account created before the audit columns existed has no status
// change on record: both fields must be null rather than a zero time or
// an empty name.
func TestAdminUserDetailStatusAuditIsNullWhenNeverChanged(t *testing.T) {
	u := student(uuid.New())
	svc := detailService([]*model.User{u}, nil, &fakeRollup{})

	d, err := svc.Detail(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if d.StatusChangedAt != nil || d.StatusChangedByName != nil {
		t.Errorf("expected no status audit, got %v by %v", d.StatusChangedAt, d.StatusChangedByName)
	}
	body, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{`"status_changed_at":null`, `"status_changed_by_name":null`, `"class_names":[]`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("expected %s in %s", want, body)
		}
	}
}

// users.status_changed_by is ON DELETE SET NULL, so a referenced admin
// who is really gone leaves the column null. A row that is still
// referenced but no longer readable (removed outside that FK) must not
// fail the whole request: the timestamp still says when it happened, and
// the name is simply unknown.
func TestAdminUserDetailMissingActingAdminIsNotAnError(t *testing.T) {
	changed := time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)
	missing := uuid.New()
	u := student(uuid.New())
	u.StatusChangedBy, u.StatusChangedAt = &missing, &changed
	svc := detailService([]*model.User{u}, nil, &fakeRollup{})

	d, err := svc.Detail(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("a missing acting admin must not fail the request: %v", err)
	}
	if d.StatusChangedByName != nil {
		t.Errorf("expected an unknown name to be null, got %v", *d.StatusChangedByName)
	}
	if d.StatusChangedAt == nil || !d.StatusChangedAt.Time.Equal(changed) {
		t.Errorf("the change is still on record: expected %v, got %v", changed, d.StatusChangedAt)
	}
}

// An admin account that has since been soft-deleted still made the
// change: the audit trail keeps the name rather than losing who did it.
func TestAdminUserDetailSoftDeletedActingAdminKeepsItsName(t *testing.T) {
	changed := time.Date(2026, 11, 28, 10, 30, 0, 0, time.UTC)
	admin := &model.User{ID: uuid.New(), FullName: "Pak Budi", Role: model.RoleAdmin, IsDeleted: true}
	u := student(uuid.New())
	u.StatusChangedBy, u.StatusChangedAt = &admin.ID, &changed
	svc := detailService([]*model.User{u, admin}, nil, &fakeRollup{})

	d, err := svc.Detail(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if d.StatusChangedByName == nil || *d.StatusChangedByName != "Pak Budi" {
		t.Errorf("expected the audit trail to keep the admin's name, got %v", d.StatusChangedByName)
	}
}

// There is no literacy backend yet. The two fields exist so the web app
// can render the screen now and need no change when they are filled in,
// which means they must serialise as null — never as 0, which would read
// as a real score of zero.
func TestAdminUserDetailLiteracyScoresAreNull(t *testing.T) {
	u := student(uuid.New())
	svc := detailService([]*model.User{u}, nil, &fakeRollup{})

	d, err := svc.Detail(context.Background(), u.ID)
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if d.AILiteracyScore != nil || d.GeneralLiteracyScore != nil {
		t.Errorf("expected no literacy scores, got %v and %v", d.AILiteracyScore, d.GeneralLiteracyScore)
	}
	body, err := json.Marshal(d)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	for _, want := range []string{`"ai_literacy_score":null`, `"general_literacy_score":null`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("expected %s in %s", want, body)
		}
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

// The last active admin must not be able to be demoted out of the admin
// role: that would leave the platform with nobody who can approve
// accounts. The count is the repository's (it holds the advisory lock);
// the service's job is to report it as a conflict rather than a 500.
func TestChangeRoleRefusesDemotingTheLastAdmin(t *testing.T) {
	admin := activeAdmin()
	repo := &roleUsers{t: t, err: repository.ErrLastAdmin}
	svc := NewUserAdminService(repo, nil, nil)

	_, err := svc.ChangeRole(context.Background(), admin, uuid.New(), model.RoleTeacher)
	if msg := conflict(t, err); !strings.Contains(msg, "last active admin") {
		t.Errorf("the message must say why it was refused, got %q", msg)
	}
}

// An admin must not be able to demote themselves: they would lose the
// admin screens mid-request, and two admins demoting each other at once
// could leave none. It is refused before the repository is asked at all,
// so no transaction is even opened.
func TestChangeRoleRefusesSelfDemotion(t *testing.T) {
	admin := activeAdmin()
	repo := &roleUsers{t: t}
	svc := NewUserAdminService(repo, nil, nil)

	_, err := svc.ChangeRole(context.Background(), admin, admin.ID, model.RoleStudent)
	if msg := conflict(t, err); !strings.Contains(msg, "your own account") {
		t.Errorf("expected the house self-action message, got %q", msg)
	}
	if len(repo.calls) != 0 {
		t.Errorf("a self-demotion must be refused before any repository call, got %v", repo.calls)
	}
}

// A teacher's classes reference them by owner_id. Making them a student
// would leave those classes owned by someone who cannot own a class:
// invisible to the teacher views and unmanageable. Refuse, and say how
// many classes stand in the way so the admin knows what to reassign.
func TestChangeRoleRefusesTeacherWhoOwnsClasses(t *testing.T) {
	admin := activeAdmin()
	repo := &roleUsers{t: t, err: &repository.RoleDataError{Kind: repository.RoleDataClasses, N: 3}}
	svc := NewUserAdminService(repo, nil, nil)

	u, err := svc.ChangeRole(context.Background(), admin, uuid.New(), model.RoleStudent)
	msg := conflict(t, err)
	if !strings.Contains(msg, "3 classes") {
		t.Errorf("the message must say how many classes block the change, got %q", msg)
	}
	if u != nil {
		t.Errorf("expected no user alongside the refusal, got %+v", u)
	}
}

// The mirror case: a student's enrollments reference them by student_id,
// so a student with enrollments cannot become a teacher or an admin until
// those enrollments are removed.
func TestChangeRoleRefusesStudentWithEnrollments(t *testing.T) {
	admin := activeAdmin()
	repo := &roleUsers{t: t, err: &repository.RoleDataError{Kind: repository.RoleDataEnrollments, N: 2}}
	svc := NewUserAdminService(repo, nil, nil)

	_, err := svc.ChangeRole(context.Background(), admin, uuid.New(), model.RoleTeacher)
	if msg := conflict(t, err); !strings.Contains(msg, "2 classes") {
		t.Errorf("the message must say how many enrollments block the change, got %q", msg)
	}
}

// The happy path: an account with no data of its old role changes role,
// and the acting admin is handed to the repository, which needs it to
// refuse a self-demotion under the lock.
func TestChangeRoleAllowsAUserWithNoData(t *testing.T) {
	admin := activeAdmin()
	target := uuid.New()
	repo := &roleUsers{t: t}
	svc := NewUserAdminService(repo, nil, nil)

	u, err := svc.ChangeRole(context.Background(), admin, target, model.RoleTeacher)
	if err != nil {
		t.Fatalf("change role: %v", err)
	}
	if u == nil || u.ID != target || u.Role != model.RoleTeacher {
		t.Fatalf("expected the updated user, got %+v", u)
	}
	if len(repo.calls) != 1 {
		t.Fatalf("expected one repository call, got %v", repo.calls)
	}
	got := repo.calls[0]
	if got.id != target || got.to != model.RoleTeacher || got.by != admin.ID {
		t.Errorf("wrong call: %+v (want %v -> teacher by %v)", got, target, admin.ID)
	}
}

// Asking for the role a user already has is idempotent, not a conflict:
// the web app may re-send a role it believes is pending, and answering
// 409 would make a settled state look broken. The repository short-
// circuits it without writing (see TestRoleChangePlan), and none of the
// data guards apply — the data a user holds is the data their current
// role may hold.
func TestChangeRoleToTheSameRoleIsANoOp(t *testing.T) {
	admin := activeAdmin()
	target := uuid.New()
	repo := &roleUsers{t: t}
	svc := NewUserAdminService(repo, nil, nil)

	u, err := svc.ChangeRole(context.Background(), admin, target, model.RoleStudent)
	if err != nil {
		t.Fatalf("re-sending the current role must succeed, got %v", err)
	}
	if u == nil || u.Role != model.RoleStudent {
		t.Fatalf("expected the unchanged user, got %+v", u)
	}
}

// An admin may change their own role to the one they already have: it
// writes nothing, so the self-demotion guard must not turn a no-op into
// a 409.
func TestChangeRoleToOwnCurrentRoleIsAllowed(t *testing.T) {
	admin := activeAdmin()
	repo := &roleUsers{t: t}
	svc := NewUserAdminService(repo, nil, nil)

	if _, err := svc.ChangeRole(context.Background(), admin, admin.ID, model.RoleAdmin); err != nil {
		t.Fatalf("re-sending your own current role must succeed, got %v", err)
	}
}

// An id nobody holds (or a soft-deleted account) is a 404, as it is on
// every other admin route, not a 409.
func TestChangeRoleUnknownUserIsNotFound(t *testing.T) {
	admin := activeAdmin()
	repo := &roleUsers{t: t, err: repository.ErrUserNotFound}
	svc := NewUserAdminService(repo, nil, nil)

	_, err := svc.ChangeRole(context.Background(), admin, uuid.New(), model.RoleTeacher)
	if _, ok := IsValueError(err); !ok {
		t.Fatalf("expected a ValueError the handler maps to 404, got %T: %v", err, err)
	}
}

// ownsClassesUsers refuses a status change the way the repository does for
// a teacher who still owns classes.
type ownsClassesUsers struct{ repository.UserRepository }

func (ownsClassesUsers) ChangeStatus(context.Context, uuid.UUID, []model.UserStatus, model.UserStatus, uuid.UUID) (*model.User, error) {
	return nil, &repository.OwnsClassesError{N: 2}
}

// PRD R-3: a teacher who owns classes cannot be deactivated until the
// classes are reassigned.
func TestSuspendRefusesTeacherWhoOwnsClasses(t *testing.T) {
	svc := NewUserAdminService(ownsClassesUsers{}, nil, nil)
	_, err := svc.Suspend(context.Background(), activeAdmin(), uuid.New())
	if msg := conflict(t, err); !strings.Contains(msg, "2 classes") || !strings.Contains(msg, "Reassign") {
		t.Fatalf("message %q", msg)
	}
}
