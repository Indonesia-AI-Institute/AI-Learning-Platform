package service

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Tests for the admin redesign (WP-14, D-021, D-022).

// countUsers answers CountByRoleAndStatus and Get for the services below;
// anything else panics on the embedded nil interface.
type countUsers struct {
	repository.UserRepository
	counts  []repository.RoleStatusCount
	byID    map[uuid.UUID]*model.User
	pending []model.User
	asked   *repository.UserFilter
}

func (u *countUsers) CountByRoleAndStatus(context.Context) ([]repository.RoleStatusCount, error) {
	return u.counts, nil
}

func (u *countUsers) Get(_ context.Context, id uuid.UUID) (*model.User, error) {
	return u.byID[id], nil
}

func (u *countUsers) AdminRows(context.Context, []uuid.UUID) (map[uuid.UUID]repository.AdminRowData, error) {
	return map[uuid.UUID]repository.AdminRowData{}, nil
}

func (u *countUsers) List(_ context.Context, f repository.UserFilter, _, limit int) ([]model.User, error) {
	u.asked = &f
	return u.pending[:min(limit, len(u.pending))], nil
}

func intp(n int) *int { return &n }

// PRD A-4, D-021: the admin sees one literacy result per student: not
// taken, in progress, grading while an essay is Pending or Failed (no
// score), or final with its score and percentage. Teachers and admins have
// no literacy result and no chats; a student's newest chats are listed.
func TestAdminUserDetailLiteracy(t *testing.T) {
	submitted := time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		role      model.UserRole
		attempt   *model.LiteracyAttempt
		chats     int
		want      *model.AdminUserLiteracy
		wantChats int
	}{
		{name: "not taken", role: model.RoleStudent, want: &model.AdminUserLiteracy{Status: model.LiteracyNotTaken}},
		{name: "in progress", role: model.RoleStudent,
			attempt: &model.LiteracyAttempt{Status: model.AttemptInProgress},
			want:    &model.AdminUserLiteracy{Status: model.LiteracyInProgress}},
		{name: "grading: an essay pending, no score", role: model.RoleStudent,
			attempt: &model.LiteracyAttempt{Status: model.AttemptSubmitted, SubmittedAt: &submitted, MCScore: 7, MCMax: 10, EssayMax: 10},
			want:    &model.AdminUserLiteracy{Status: model.LiteracyGrading}},
		{name: "final with score and percent", role: model.RoleStudent,
			attempt: &model.LiteracyAttempt{Status: model.AttemptSubmitted, SubmittedAt: &submitted, IsFinal: true,
				MCScore: 7, MCMax: 10, EssayScore: 8, EssayMax: 10},
			want: &model.AdminUserLiteracy{Status: model.LiteracyFinal, Score: intp(15), MaxScore: intp(20), Percent: intp(75)}},
		{name: "student chats capped at three", role: model.RoleStudent, chats: 5,
			want: &model.AdminUserLiteracy{Status: model.LiteracyNotTaken}, wantChats: 3},
		{name: "teacher: no literacy, no chats", role: model.RoleTeacher, chats: 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			u := &model.User{ID: uuid.New(), Role: c.role, Status: model.StatusActive}
			ins := &fakeInsights{attempt: c.attempt}
			for i := 0; i < c.chats; i++ {
				ins.chats = append(ins.chats, repository.UserChatRow{SessionID: uuid.New(), TaskTitle: "Task", ClassName: "VII-A", Messages: 4})
			}
			svc := NewUserAdminService(&countUsers{byID: map[uuid.UUID]*model.User{u.ID: u}}, nil, &fakeRollup{}, ins)
			d, err := svc.Detail(context.Background(), activeAdmin(), u.ID)
			if err != nil {
				t.Fatal(err)
			}
			if (d.Literacy == nil) != (c.want == nil) {
				t.Fatalf("literacy %+v, want %+v", d.Literacy, c.want)
			}
			if c.want != nil {
				got := *d.Literacy
				got.SubmittedAt = nil
				gj, _ := json.Marshal(got)
				wj, _ := json.Marshal(*c.want)
				if string(gj) != string(wj) {
					t.Errorf("literacy %s, want %s", gj, wj)
				}
			}
			if len(d.RecentChats) != c.wantChats {
				t.Errorf("%d chats, want %d", len(d.RecentChats), c.wantChats)
			}
		})
	}
}

// PRD p.4 (the role is fixed once the user has class data), R-1 (the last
// admin) and your own account: the detail says which roles are open, in
// the words ChangeRole refuses with. The current role is always "open".
func TestAdminUserRoleOptions(t *testing.T) {
	type want map[string]string // role -> reason part, "" = allowed
	cases := []struct {
		name   string
		role   model.UserRole
		self   bool
		admins int64
		data   repository.RoleData
		want   want
	}{
		{name: "student with no class data", role: model.RoleStudent,
			want: want{"student": "", "teacher": "", "admin": ""}},
		{name: "enrolled student is locked", role: model.RoleStudent, data: repository.RoleData{Enrollments: 2},
			want: want{"student": "", "teacher": "enrolled in 2 classes", "admin": "enrolled in 2 classes"}},
		{name: "teacher who owns classes is locked, admin too (D-043)", role: model.RoleTeacher, data: repository.RoleData{OwnedClasses: 1},
			want: want{"student": "(1 class owned)", "teacher": "", "admin": "(1 class owned)"}},
		{name: "student with chats only is locked", role: model.RoleStudent, data: repository.RoleData{ChatClasses: 1},
			want: want{"student": "", "teacher": "chats in 1 class", "admin": "chats in 1 class"}},
		{name: "your own account", role: model.RoleAdmin, self: true, admins: 2,
			want: want{"student": "your own account", "teacher": "your own account", "admin": ""}},
		{name: "the last active admin", role: model.RoleAdmin, admins: 1,
			want: want{"student": "last active admin", "teacher": "last active admin", "admin": ""}},
		{name: "one of two admins", role: model.RoleAdmin, admins: 2,
			want: want{"student": "", "teacher": "", "admin": ""}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			admin := activeAdmin()
			u := &model.User{ID: uuid.New(), Role: c.role, Status: model.StatusActive}
			if c.self {
				u = admin
			}
			users := &countUsers{byID: map[uuid.UUID]*model.User{u.ID: u},
				counts: []repository.RoleStatusCount{{Role: model.RoleAdmin, Status: model.StatusActive, N: c.admins}}}
			svc := NewUserAdminService(users, nil, &fakeRollup{}, &fakeInsights{data: c.data})
			d, err := svc.Detail(context.Background(), admin, u.ID)
			if err != nil {
				t.Fatal(err)
			}
			if len(d.RoleOptions) != 3 {
				t.Fatalf("options %+v", d.RoleOptions)
			}
			for _, o := range d.RoleOptions {
				part := c.want[o.Role]
				if part == "" {
					if !o.Allowed || o.Reason != nil {
						t.Errorf("%s: %+v, want allowed", o.Role, o)
					}
					continue
				}
				if o.Allowed || o.Reason == nil || !strings.Contains(*o.Reason, part) {
					t.Errorf("%s: %+v, want blocked with %q", o.Role, o, part)
				}
			}
		})
	}
}

// approveUsers records how an approval reached the repository.
type approveUsers struct {
	repository.UserRepository
	plain    bool
	withRole *model.UserRole
	err      error
}

func (u *approveUsers) ChangeStatus(_ context.Context, id uuid.UUID, _ []model.UserStatus, to model.UserStatus, _ uuid.UUID) (*model.User, error) {
	u.plain = true
	return &model.User{ID: id, Status: to, Role: model.RoleStudent}, nil
}

func (u *approveUsers) ChangeStatusAndRole(_ context.Context, id uuid.UUID, _ []model.UserStatus, to model.UserStatus,
	role *model.UserRole, _ uuid.UUID) (*model.User, error) {
	if u.err != nil {
		return nil, u.err
	}
	u.withRole = role
	return &model.User{ID: id, Status: to, Role: *role}, nil
}

// PRD R-7, AS-2: approving lets the admin confirm or change the requested
// role, to Teacher or Student, in one transaction. No role is a plain
// approval; Admin is refused; the repository's refusals read as conflicts.
func TestApproveAs(t *testing.T) {
	teacher, admin := model.RoleTeacher, model.RoleAdmin
	cases := []struct {
		name       string
		role       *model.UserRole
		self       bool
		repoErr    error
		wantPlain  bool
		wantRole   *model.UserRole
		wantErrMsg string
		wantValue  bool
	}{
		{name: "no role: plain approval", wantPlain: true},
		{name: "approve as teacher", role: &teacher, wantRole: &teacher},
		{name: "admin is refused", role: &admin, wantValue: true, wantErrMsg: "only be created by an Admin"},
		{name: "your own account", role: &teacher, self: true, wantErrMsg: "your own account"},
		{name: "already active", role: &teacher, repoErr: &repository.StatusConflictError{Current: model.StatusActive},
			wantErrMsg: "Cannot approve a user who is active."},
		{name: "role data blocks the change", role: &teacher,
			repoErr: &repository.RoleDataError{Kind: repository.RoleDataEnrollments, N: 1}, wantErrMsg: "enrolled in 1 class"},
		{name: "unknown user", role: &teacher, repoErr: repository.ErrUserNotFound, wantValue: true, wantErrMsg: "User not found."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := activeAdmin()
			target := uuid.New()
			if c.self {
				target = a.ID
			}
			repo := &approveUsers{err: c.repoErr}
			u, err := NewUserAdminService(repo, nil, nil, nil).ApproveAs(context.Background(), a, target, c.role)
			if c.wantErrMsg != "" {
				if err == nil || !strings.Contains(err.Error(), c.wantErrMsg) {
					t.Fatalf("err %v, want %q", err, c.wantErrMsg)
				}
				if _, isValue := IsValueError(err); isValue != c.wantValue {
					t.Fatalf("value error %v, want %v (%T)", isValue, c.wantValue, err)
				}
				if !c.wantValue && !isConflict(err) {
					t.Fatalf("want a conflict, got %T", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if u.Status != model.StatusActive || repo.plain != c.wantPlain ||
				(c.wantRole != nil && (repo.withRole == nil || *repo.withRole != *c.wantRole)) {
				t.Fatalf("user %+v plain %v role %v", u, repo.plain, repo.withRole)
			}
		})
	}
}

// AS-1, D-021: Generate is the default; a typed password is kept when it
// meets the PRD's rule (8+ characters, letters and digits) and refused
// otherwise. Either way the account is Active and must change it.
func TestCreateUserPassword(t *testing.T) {
	cases := []struct {
		name     string
		password string
		wantErr  bool
	}{
		{name: "generated when none is typed"},
		{name: "typed and kept", password: "kelas7a2026"},
		{name: "too short", password: "ab12", wantErr: true},
		{name: "letters only", password: "onlyletters", wantErr: true},
		{name: "digits only", password: "1234567890", wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel() // hashing is slow
			repo := &importUsers{}
			id := "2024-1"
			u, pw, err := NewUserAdminService(repo, nil, nil, nil).Create(context.Background(),
				RegisterInput{FullName: "Budi", Email: "budi@school.sch.id", Role: model.RoleStudent, IDNumber: &id, Password: c.password})
			if c.wantErr {
				if !isValue(err, utils.PasswordRuleMessage) || len(repo.created) != 0 {
					t.Fatalf("err %v, created %d; want the rule message and nothing created", err, len(repo.created))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.password != "" && pw != c.password {
				t.Fatalf("password %q, want the typed one", pw)
			}
			if !utils.CheckPassword(pw, u.HashedPassword) || u.Status != model.StatusActive || !u.MustChangePassword {
				t.Fatalf("user %+v with password %q", u, pw)
			}
		})
	}
}

// dashInsights is the insights repository behind the admin Dashboard.
type dashInsights struct {
	repository.AdminInsightsRepository
	dates       []repository.ClassDates
	since       time.Time
	chats       int64
	waiting     int64
	unreachable int64
	failing     int64
	completed   int64
	completedAt time.Time
	levels      map[model.ICAPLevel]int64
	levelsSince time.Time
	runs        map[string][]string
	runsSince   time.Time
	runsN       int
	attempts    []repository.AdminAttemptRow
	names       map[uuid.UUID][]string
	submitted   int64
	submittedAt time.Time
	avg         *float64
	avgN        int64
}

func (f *dashInsights) AttemptsSubmittedSince(_ context.Context, since time.Time) (int64, error) {
	f.submittedAt = since
	return f.submitted, nil
}

func (f *dashInsights) LiteracyAverage(context.Context) (*float64, int64, error) {
	return f.avg, f.avgN, nil
}

func (f *dashInsights) ChatsCompletedSince(_ context.Context, since time.Time) (int64, error) {
	f.completedAt = since
	return f.completed, nil
}

func (f *dashInsights) ICAPLevelsSince(_ context.Context, since time.Time) (map[model.ICAPLevel]int64, error) {
	f.levelsSince = since
	return f.levels, nil
}

func (f *dashInsights) RecentJobRuns(_ context.Context, since time.Time, n int) (map[string][]string, error) {
	f.runsSince, f.runsN = since, n
	return f.runs, nil
}

func (f *dashInsights) ClassDates(context.Context) ([]repository.ClassDates, error) {
	return f.dates, nil
}

func (f *dashInsights) ChatsSince(_ context.Context, since time.Time) (int64, error) {
	f.since = since
	return f.chats, nil
}

func (f *dashInsights) AttemptsWaitingGrading(context.Context) (int64, error) { return f.waiting, nil }

func (f *dashInsights) UnreachableProviders(context.Context) (int64, error) {
	return f.unreachable, nil
}

func (f *dashInsights) FailingClassifications(context.Context) (int64, error) {
	return f.failing, nil
}

func (f *dashInsights) RecentAttempts(_ context.Context, limit int) ([]repository.AdminAttemptRow, error) {
	return f.attempts[:min(limit, len(f.attempts))], nil
}

func (f *dashInsights) ClassNames(context.Context, []uuid.UUID) (map[uuid.UUID][]string, error) {
	return f.names, nil
}

// PRD A-1, DASH, D-021, D-032: People counts active accounts by role and
// the pending registrations; Classes counts states from the dates on the
// school day; Activity is chats started and completed in the last 7 school
// days; the ICAP mix is the last 30 school days; Needs attention has
// pending registrations, attempts waiting for grading, unreachable
// connections, failing classification jobs and failing scheduler jobs.
// No figure is null any more. The panels list the 4 newest pending
// registrations and submitted attempts, with a score only when final.
func TestAdminDashboard(t *testing.T) {
	// 2026-12-11 10:00 WIB.
	now := time.Date(2026, 12, 11, 3, 0, 0, 0, time.UTC)
	studentA, studentB := uuid.New(), uuid.New()
	counts := []repository.RoleStatusCount{
		{Role: model.RoleAdmin, Status: model.StatusActive, N: 2},
		{Role: model.RoleTeacher, Status: model.StatusActive, N: 12},
		{Role: model.RoleStudent, Status: model.StatusActive, N: 150},
		{Role: model.RoleStudent, Status: model.StatusPending, N: 5},
		{Role: model.RoleTeacher, Status: model.StatusPending, N: 1},
		{Role: model.RoleStudent, Status: model.StatusSuspended, N: 3},
		{Role: model.RoleStudent, Status: model.StatusRejected, N: 4},
	}
	pending := make([]model.User, 6)
	for i := range pending {
		pending[i] = model.User{ID: uuid.New(), FullName: "P", Role: model.RoleStudent, Status: model.StatusPending}
	}
	ins := &dashInsights{
		dates: []repository.ClassDates{
			{StartDate: day("2026-12-01"), EndDate: day("2026-12-31")}, // active
			{StartDate: day("2026-12-11"), EndDate: day("2026-12-11")}, // active (today)
			{StartDate: day("2026-12-12"), EndDate: day("2027-01-31")}, // upcoming
			{StartDate: day("2026-11-01"), EndDate: day("2026-12-10")}, // ended
		},
		chats: 37, waiting: 2, unreachable: 1, failing: 3, completed: 21,
		levels: map[model.ICAPLevel]int64{model.ICAPConstructive: 3, model.ICAPPassive: 1, "": 2},
		runs: map[string][]string{
			"ended_task_check": {model.RunFailed, model.RunFailed, model.RunFailed},
			"other_job":        {model.RunFailed, model.RunSucceeded, model.RunFailed},
		},
		attempts: []repository.AdminAttemptRow{
			{AttemptID: uuid.New(), StudentID: studentA, StudentName: "Rani", MCScore: 7, MCMax: 10, EssayScore: 8, EssayMax: 10, IsFinal: true},
			{AttemptID: uuid.New(), StudentID: studentB, StudentName: "Andi", MCScore: 6, MCMax: 10, EssayMax: 10},
		},
		names:     map[uuid.UUID][]string{studentA: {"Physics 11-A"}},
		submitted: 9, avg: refOf(71.5), avgN: 40,
	}
	users := &countUsers{counts: counts, pending: pending}
	svc := NewAdminDashboardService(users, ins)
	svc.now = func() time.Time { return now }
	d, err := svc.Dashboard(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(d)
	cards, _ := json.Marshal([]any{d.People, d.Classes, d.Activity, d.ICAPMix, d.NeedsAttention})

	checks := []struct {
		name string
		ok   bool
	}{
		{"people by role, active only; total leaves out the rejected", d.People == model.AdminPeople{
			Total: 173, Admins: 2, Teachers: 12, Students: 150, Pending: 6}},
		// The design's Literacy attempts and Average score cards (D-034).
		{"literacy attempts in the same 7 school days", d.Literacy.Attempts7d == 9 &&
			ins.submittedAt.Equal(time.Date(2026, 12, 5, 0, 0, 0, 0, model.SchoolZone))},
		{"average score rounded to a whole percent", d.Literacy.AverageScore != nil && *d.Literacy.AverageScore == 72},
		{"class states from dates", d.Classes == model.AdminClassCounts{Active: 2, Upcoming: 1, Ended: 1}},
		{"chats in the last 7 school days", d.Activity.ChatsStarted == 37 &&
			ins.since.Equal(time.Date(2026, 12, 5, 0, 0, 0, 0, model.SchoolZone))},
		{"pending registrations in needs attention", d.NeedsAttention.PendingRegistrations == 6},
		{"attempts waiting for grading", d.NeedsAttention.AttemptsWaitingGrading == 2},
		{"unreachable provider connections", d.NeedsAttention.UnreachableProviders == 1},
		{"chats completed in the same 7 school days", d.Activity.ChatsCompleted == 21 &&
			ins.completedAt.Equal(time.Date(2026, 12, 5, 0, 0, 0, 0, model.SchoolZone))},
		{"ICAP mix over the last 30 school days", ins.levelsSince.Equal(time.Date(2026, 11, 12, 0, 0, 0, 0, model.SchoolZone))},
		{"ICAP mix counts and shares", d.ICAPMix == model.AdminICAPMix{
			Classified: 4, NotClassified: 2,
			Levels:  model.AdminICAPLevels{Constructive: 3, Passive: 1},
			Percent: model.AdminICAPPercent{Constructive: 75, Passive: 25},
		}},
		{"no card figure is null", !strings.Contains(string(cards), "null") &&
			strings.Contains(string(cards), `"chats_completed_7d":21`)},
		{"scheduler jobs failing 3 in a row, ran in the last 24 hours", d.NeedsAttention.FailingSchedulerJobs == 1 &&
			ins.runsN == model.SchedulerAlertAfter && ins.runsSince.Equal(now.Add(-24*time.Hour))},
		// The Admin alert for ICAP jobs that failed after retries (JOB, WP-6).
		{"failing classification jobs", strings.Contains(string(body), `"failing_classification_jobs":3`)},
		{"4 newest pending, pending only", len(d.PendingRegistrations) == 4 && users.asked != nil &&
			users.asked.Status != nil && *users.asked.Status == model.StatusPending},
		{"final attempt has score and percent", len(d.RecentAttempts) == 2 && d.RecentAttempts[0].Score != nil &&
			*d.RecentAttempts[0].Score == 15 && d.RecentAttempts[0].MaxScore == 20 && *d.RecentAttempts[0].Percent == 75 &&
			strings.Join(d.RecentAttempts[0].ClassNames, ",") == "Physics 11-A"},
		{"grading attempt has no score", len(d.RecentAttempts) == 2 && d.RecentAttempts[1].Score == nil &&
			d.RecentAttempts[1].Percent == nil && d.RecentAttempts[1].ClassNames != nil},
	}
	for _, c := range checks {
		t.Run(c.name, func(t *testing.T) {
			if !c.ok {
				t.Errorf("dashboard %s", body)
			}
		})
	}
}

// D-034: the Average score card is the mean final score in whole
// percents; with no final attempt it is null (the card shows a dash), never
// a zero that looks like a real score.
func TestAdminDashboardAverageScore(t *testing.T) {
	cases := []struct {
		name string
		avg  *float64
		n    int64
		want *int
	}{
		{"no final attempt", nil, 0, nil},
		{"rounds half up", refOf(64.5), 2, refOf(65)},
		{"rounds down", refOf(64.4), 5, refOf(64)},
		{"a perfect score", refOf(100.0), 1, refOf(100)},
		{"every score zero", refOf(0.0), 3, refOf(0)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, err := NewAdminDashboardService(&countUsers{}, &dashInsights{avg: c.avg, avgN: c.n}).Dashboard(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			got := d.Literacy.AverageScore
			if (got == nil) != (c.want == nil) || (got != nil && *got != *c.want) {
				t.Fatalf("average %v, want %v", got, c.want)
			}
		})
	}
}

// D-032 Q-1, Q-2: the ICAP mix counts each level, keeps chats with no
// level apart, and rounds the shares by the largest remainder so they add
// up to exactly 100; ties go to the higher level. Nothing classified is
// all zeros, not a division by zero.
func TestICAPMix(t *testing.T) {
	cases := []struct {
		name   string
		levels map[model.ICAPLevel]int64
		want   model.AdminICAPMix
	}{
		{"nothing at all", nil, model.AdminICAPMix{}},
		{"only chats with no level", map[model.ICAPLevel]int64{"": 4}, model.AdminICAPMix{NotClassified: 4}},
		{"exact shares", map[model.ICAPLevel]int64{
			model.ICAPInteractive: 5, model.ICAPConstructive: 8, model.ICAPActive: 4, model.ICAPPassive: 3, "": 3,
		}, model.AdminICAPMix{
			Classified: 20, NotClassified: 3,
			Levels:  model.AdminICAPLevels{Interactive: 5, Constructive: 8, Active: 4, Passive: 3},
			Percent: model.AdminICAPPercent{Interactive: 25, Constructive: 40, Active: 20, Passive: 15},
		}},
		{"thirds: the tie goes to the higher level", map[model.ICAPLevel]int64{
			model.ICAPInteractive: 1, model.ICAPActive: 1, model.ICAPPassive: 1,
		}, model.AdminICAPMix{
			Classified: 3,
			Levels:     model.AdminICAPLevels{Interactive: 1, Active: 1, Passive: 1},
			Percent:    model.AdminICAPPercent{Interactive: 34, Active: 33, Passive: 33},
		}},
		{"largest remainder, not the first", map[model.ICAPLevel]int64{
			model.ICAPInteractive: 1, model.ICAPConstructive: 1, model.ICAPActive: 1, model.ICAPPassive: 4,
		}, model.AdminICAPMix{
			// 14.29, 14.29, 14.29, 57.14 → 14, 14, 14, 57 = 99, one more to a 0.29.
			Classified: 7,
			Levels:     model.AdminICAPLevels{Interactive: 1, Constructive: 1, Active: 1, Passive: 4},
			Percent:    model.AdminICAPPercent{Interactive: 15, Constructive: 14, Active: 14, Passive: 57},
		}},
		{"one level is 100", map[model.ICAPLevel]int64{model.ICAPActive: 9}, model.AdminICAPMix{
			Classified: 9,
			Levels:     model.AdminICAPLevels{Active: 9},
			Percent:    model.AdminICAPPercent{Active: 100},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := icapMix(c.levels)
			if got != c.want {
				t.Fatalf("icapMix(%v) = %+v, want %+v", c.levels, got, c.want)
			}
			p := got.Percent
			if sum := p.Interactive + p.Constructive + p.Active + p.Passive; got.Classified > 0 && sum != 100 {
				t.Fatalf("percents add up to %d", sum)
			}
		})
	}
}

// SC-5, D-032 Q-3: a job raises the Scheduler alert when its last 3
// finished runs all failed; a success breaks the streak, fewer than 3 runs
// do not alert, and every failing job counts once.
func TestAdminDashboardSchedulerAlert(t *testing.T) {
	f, s := model.RunFailed, model.RunSucceeded
	cases := []struct {
		name string
		runs map[string][]string
		want int64
	}{
		{"no runs", nil, 0},
		{"three failures in a row", map[string][]string{"a": {f, f, f}}, 1},
		{"two failures then a success", map[string][]string{"a": {f, f, s}}, 0},
		{"a success after failures", map[string][]string{"a": {s, f, f}}, 0},
		{"only two runs so far", map[string][]string{"a": {f, f}}, 0},
		{"two jobs failing, one fine", map[string][]string{"a": {f, f, f}, "b": {f, f, f}, "c": {s, s, s}}, 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			svc := NewAdminDashboardService(&countUsers{}, &dashInsights{runs: c.runs})
			d, err := svc.Dashboard(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			if d.NeedsAttention.FailingSchedulerJobs != c.want {
				t.Fatalf("failing scheduler jobs = %d, want %d", d.NeedsAttention.FailingSchedulerJobs, c.want)
			}
		})
	}
}

// refOf is a pointer to a copy of v.
func refOf[T any](v T) *T { return &v }
