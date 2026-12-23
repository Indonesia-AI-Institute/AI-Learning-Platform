package service

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// recorder is the events.Emitter of these tests. Every event a service
// emits must pass the catalog, so a property outside it fails here.
type recorder struct {
	t    *testing.T
	list []events.Event
}

// fill completes the envelope as the API's emitter would (actor, source).
var fill = events.NewQueueEmitter(nil, events.SourceAPI).Fill

func (r *recorder) Emit(ctx context.Context, e events.Event) {
	e = fill(ctx, e)
	if err := events.Validate(e); err != nil {
		r.t.Errorf("emitted an event the catalog refuses: %v", err)
	}
	r.list = append(r.list, e)
}

// only is the one event recorded, or fails.
func (r *recorder) only(t *testing.T, name string) events.Event {
	t.Helper()
	if len(r.list) != 1 || r.list[0].Name != name {
		t.Fatalf("events = %v, want one %s", r.names(), name)
	}
	return r.list[0]
}

func (r *recorder) names() []string {
	out := make([]string, len(r.list))
	for i, e := range r.list {
		out[i] = e.Name
	}
	return out
}

// propsAre checks every expected property and that there are no others.
func propsAre(t *testing.T, e events.Event, want events.Props) {
	t.Helper()
	if len(e.Properties) != len(want) {
		t.Fatalf("%s properties = %v, want %v", e.Name, e.Properties, want)
	}
	for k, v := range want {
		if got, ok := e.Properties[k]; !ok || got != v {
			t.Fatalf("%s.%s = %v, want %v", e.Name, k, got, v)
		}
	}
}

// authUsers is a user table for sign-in: one account by email.
type authUsers struct {
	repository.UserRepository
	byEmail map[string]*model.User
}

func (u *authUsers) GetByEmail(_ context.Context, email string) (*model.User, error) {
	return u.byEmail[email], nil
}

func (u *authUsers) Get(_ context.Context, id uuid.UUID) (*model.User, error) {
	for _, x := range u.byEmail {
		if x.ID == id {
			return x, nil
		}
	}
	return nil, nil
}

func (u *authUsers) Create(_ context.Context, x *model.User) error {
	u.byEmail[x.Email] = x
	return nil
}

func (u *authUsers) Update(_ context.Context, x *model.User, fields map[string]any) error {
	if v, ok := fields["must_change_password"].(bool); ok {
		x.MustChangePassword = v
	}
	return nil
}

type noBlacklist struct{}

func (noBlacklist) IsBlacklisted(context.Context, string) (bool, error) { return false, nil }
func (noBlacklist) Add(context.Context, string) error                   { return nil }

func newAuthEvents(t *testing.T, status model.UserStatus, mustChange bool) (*AuthService, *recorder, *model.User) {
	hash, err := utils.HashPassword("right-password-1")
	if err != nil {
		t.Fatal(err)
	}
	u := &model.User{ID: uuid.New(), Email: "rani@school.id", HashedPassword: hash, Role: model.RoleStudent,
		Status: status, MustChangePassword: mustChange}
	s := NewAuthService(&authUsers{byEmail: map[string]*model.User{u.Email: u}}, noBlacklist{},
		utils.NewJWT("secret", utils.AccessTokenTTL))
	r := &recorder{t: t}
	s.SetEvents(r)
	return s, r, u
}

// PRD p.36: sign-in, sign-out and password events, with the failure's
// reason; an unknown email names no user.
func TestAuthEvents(t *testing.T) {
	cases := []struct {
		name   string
		status model.UserStatus
		must   bool
		act    func(s *AuthService, u *model.User) error
		event  string
		props  events.Props
		check  func(t *testing.T, e events.Event, u *model.User)
	}{
		{name: "signed in", status: model.StatusActive,
			act: func(s *AuthService, u *model.User) error {
				_, _, err := s.Login(context.Background(), u.Email, "right-password-1")
				return err
			}, event: events.UserLoggedIn, props: events.Props{"role": "student"},
			check: func(t *testing.T, e events.Event, u *model.User) {
				if e.UserID == nil || *e.UserID != u.ID || e.SessionID == nil {
					t.Fatalf("event %+v", e)
				}
			}},
		{name: "unknown email", status: model.StatusActive,
			act: func(s *AuthService, _ *model.User) error {
				_, _, err := s.Login(context.Background(), "nobody@school.id", "x")
				return ignoreErr(err)
			}, event: events.UserLoginFailed, props: events.Props{"reason": events.LoginUnknownEmail},
			check: func(t *testing.T, e events.Event, _ *model.User) {
				if !e.Anonymous || e.UserID != nil {
					t.Fatalf("event %+v", e)
				}
			}},
		{name: "wrong password", status: model.StatusActive,
			act: func(s *AuthService, u *model.User) error {
				_, _, err := s.Login(context.Background(), u.Email, "wrong")
				return ignoreErr(err)
			}, event: events.UserLoginFailed, props: events.Props{"reason": events.LoginWrongPassword}},
		{name: "pending account", status: model.StatusPending,
			act: func(s *AuthService, u *model.User) error {
				_, _, err := s.Login(context.Background(), u.Email, "right-password-1")
				return ignoreErr(err)
			}, event: events.UserLoginFailed, props: events.Props{"reason": events.LoginPending}},
		{name: "rejected account", status: model.StatusRejected,
			act: func(s *AuthService, u *model.User) error {
				_, _, err := s.Login(context.Background(), u.Email, "right-password-1")
				return ignoreErr(err)
			}, event: events.UserLoginFailed, props: events.Props{"reason": events.LoginRejected}},
		{name: "suspended account is deactivated (D-038)", status: model.StatusSuspended,
			act: func(s *AuthService, u *model.User) error {
				_, _, err := s.Login(context.Background(), u.Email, "right-password-1")
				return ignoreErr(err)
			}, event: events.UserLoginFailed, props: events.Props{"reason": events.LoginDeactivated}},
		{name: "forced password change", status: model.StatusActive, must: true,
			act: func(s *AuthService, u *model.User) error {
				return s.ChangePassword(context.Background(), u, "right-password-1", "new-password-22")
			}, event: events.PasswordChanged, props: events.Props{"forced": true}},
		{name: "voluntary password change", status: model.StatusActive,
			act: func(s *AuthService, u *model.User) error {
				return s.ChangePassword(context.Background(), u, "right-password-1", "new-password-22")
			}, event: events.PasswordChanged, props: events.Props{"forced": false}},
		{name: "refused password change records nothing", status: model.StatusActive,
			act: func(s *AuthService, u *model.User) error {
				return ignoreErr(s.ChangePassword(context.Background(), u, "wrong", "new-password-22"))
			}},
		{name: "registration", status: model.StatusActive,
			act: func(s *AuthService, _ *model.User) error {
				_, err := s.Register(context.Background(), RegisterInput{FullName: "Budi", Email: "budi@school.id",
					Password: "budi-password-1", Role: model.RoleTeacher})
				return err
			}, event: events.RegistrationSubmitted, props: events.Props{"requested_role": "teacher"}},
		{name: "signed out", status: model.StatusActive,
			act: func(s *AuthService, u *model.User) error {
				token, _, err := s.Login(context.Background(), u.Email, "right-password-1")
				if err != nil {
					return err
				}
				return s.Logout(context.Background(), token)
			}, event: events.UserLoggedOut, props: events.Props{"session_minutes": 0}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s, r, u := newAuthEvents(t, c.status, c.must)
			if err := c.act(s, u); err != nil {
				t.Fatal(err)
			}
			if c.event == events.UserLoggedOut {
				r.list = r.list[1:] // the sign-in before it
			}
			if c.event == "" {
				if len(r.list) != 0 {
					t.Fatalf("events = %v, want none", r.names())
				}
				return
			}
			e := r.only(t, c.event)
			propsAre(t, e, c.props)
			if c.check != nil {
				c.check(t, e, u)
			}
		})
	}
}

// ignoreErr drops the refusal a case expects; the events are its result.
func ignoreErr(error) error { return nil }

// adminUsers serves the account an admin acts on.
type eventAdminUsers struct {
	recordingUsers
	target *model.User
}

func (u *eventAdminUsers) Get(context.Context, uuid.UUID) (*model.User, error) { return u.target, nil }
func (u *eventAdminUsers) Update(context.Context, *model.User, map[string]any) error {
	return nil
}
func (u *eventAdminUsers) GetByEmail(context.Context, string) (*model.User, error) { return nil, nil }
func (u *eventAdminUsers) Create(context.Context, *model.User) error               { return nil }

// PRD p.36: an admin's account actions name the admin and the account;
// a refused action records nothing.
func TestAccountEvents(t *testing.T) {
	cases := []struct {
		name  string
		act   func(s *UserAdminService, ctx context.Context, a *model.User, target uuid.UUID) error
		event string
		extra events.Props
	}{
		{"approve", func(s *UserAdminService, ctx context.Context, a *model.User, id uuid.UUID) error {
			_, err := s.Approve(ctx, a, id)
			return err
		}, events.RegistrationApproved, events.Props{"final_role": "student"}},
		{"reject", func(s *UserAdminService, ctx context.Context, a *model.User, id uuid.UUID) error {
			_, err := s.Reject(ctx, a, id)
			return err
		}, events.RegistrationRejected, nil},
		{"suspend", func(s *UserAdminService, ctx context.Context, a *model.User, id uuid.UUID) error {
			_, err := s.Suspend(ctx, a, id)
			return err
		}, events.UserDeactivated, nil},
		{"reactivate", func(s *UserAdminService, ctx context.Context, a *model.User, id uuid.UUID) error {
			_, err := s.Reactivate(ctx, a, id)
			return err
		}, events.UserReactivated, nil},
		{"reset password", func(s *UserAdminService, ctx context.Context, a *model.User, id uuid.UUID) error {
			_, _, err := s.ResetPassword(ctx, a, id)
			return err
		}, events.PasswordResetByAdmin, nil},
		{"suspend yourself is refused", func(s *UserAdminService, ctx context.Context, a *model.User, _ uuid.UUID) error {
			_, err := s.Suspend(ctx, a, a.ID)
			return ignoreErr(err)
		}, "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := activeAdmin()
			target := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
			s := NewUserAdminService(&eventAdminUsers{target: target}, nil, nil, nil)
			r := &recorder{t: t}
			s.SetEvents(r)
			ctx := events.WithActor(context.Background(), events.Actor{UserID: a.ID, Role: "admin"})
			if err := c.act(s, ctx, a, target.ID); err != nil {
				t.Fatal(err)
			}
			if c.event == "" {
				if len(r.list) != 0 {
					t.Fatalf("events = %v, want none", r.names())
				}
				return
			}
			want := events.Props{"by_admin": a.ID.String(), "target_user_id": target.ID.String()}
			for k, v := range c.extra {
				want[k] = v
			}
			propsAre(t, r.only(t, c.event), want)
		})
	}
}

// PRD p.36: an account made by hand or by CSV says which.
func TestUserCreatedSource(t *testing.T) {
	a := activeAdmin()
	ctx := events.WithActor(context.Background(), events.Actor{UserID: a.ID, Role: "admin"})
	cases := []struct{ name, source string }{
		{"by form", events.SourceForm},
		{"by CSV", events.SourceCSV},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := NewUserAdminService(&eventAdminUsers{}, nil, nil, nil)
			r := &recorder{t: t}
			s.SetEvents(r)
			u, _, err := s.create(ctx, RegisterInput{FullName: "Sari", Email: "sari@school.id", Role: model.RoleTeacher}, c.source)
			if err != nil {
				t.Fatal(err)
			}
			propsAre(t, r.only(t, events.UserCreated), events.Props{"role": "teacher", "source": c.source,
				"by_admin": a.ID.String(), "target_user_id": u.ID.String()})
		})
	}
}

// PRD p.36: classes, invitations, joining and removal. A join refused for
// an unknown, expired or ended code keeps its reason (the student sees
// one message for the first two).
func TestClassEvents(t *testing.T) {
	type fixture struct {
		w     *world
		owner *model.User
		class *model.Class
	}
	student := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	teacherCtx := func(f *fixture) context.Context {
		return events.WithActor(context.Background(), events.Actor{UserID: f.owner.ID, Role: "teacher"})
	}
	code := func(f *fixture) string {
		c, _, err := f.w.adminSvc.InviteCode(context.Background(), f.class.ID, false)
		if err != nil {
			panic(err)
		}
		return c
	}
	cases := []struct {
		name  string
		act   func(t *testing.T, f *fixture)
		event string
		props events.Props
	}{
		{name: "class created", act: func(t *testing.T, f *fixture) {
			if _, err := f.w.classSvc.Create(teacherCtx(f), f.owner, classIn("Chemistry 8B", "2026-12-01", "2027-06-30")); err != nil {
				t.Fatal(err)
			}
		}, event: events.ClassCreated, props: events.Props{"by_role": "teacher"}},
		{name: "a refused class records nothing", act: func(t *testing.T, f *fixture) {
			_, _ = f.w.classSvc.Create(context.Background(), student, classIn("Chemistry 8B", "2026-12-01", "2027-06-30"))
		}},
		{name: "invitation code regenerated", act: func(t *testing.T, f *fixture) {
			if _, _, err := f.w.adminSvc.InviteCode(teacherCtx(f), f.class.ID, true); err != nil {
				t.Fatal(err)
			}
		}, event: events.InvitationCodeGenerated, props: events.Props{"by_role": "teacher"}},
		{name: "unknown code", act: func(t *testing.T, f *fixture) {
			_, _ = f.w.adminSvc.ClassForInviteCode(context.Background(), "ZZZZZZZZ")
		}, event: events.ClassJoinFailed, props: events.Props{"reason": events.JoinInvalidCode}},
		{name: "expired code", act: func(t *testing.T, f *fixture) {
			c := code(f)
			f.w.adminSvc.now = func() time.Time { return clock.Add(InviteCodeTTL + time.Minute) }
			_, _ = f.w.adminSvc.ClassForInviteCode(context.Background(), c)
		}, event: events.ClassJoinFailed, props: events.Props{"reason": events.JoinExpiredCode}},
		{name: "ended class", act: func(t *testing.T, f *fixture) {
			c := code(f)
			f.class.EndDate = day("2026-12-06")
			_, _ = f.w.adminSvc.ClassForInviteCode(context.Background(), c)
		}, event: events.ClassJoinFailed, props: events.Props{"reason": events.JoinClassEnded}},
		{name: "joined", act: func(t *testing.T, f *fixture) {
			if _, _, err := f.w.enrollSvc.Join(context.Background(), student, f.class.ID); err != nil {
				t.Fatal(err)
			}
		}, event: events.ClassJoined, props: events.Props{"class_state": "active"}},
		{name: "a second join records nothing", act: func(t *testing.T, f *fixture) {
			f.w.enrollments.enroll(student.ID, f.class.ID)
			if _, _, err := f.w.enrollSvc.Join(context.Background(), student, f.class.ID); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "a code still valid records nothing", act: func(t *testing.T, f *fixture) {
			if _, _, err := f.w.adminSvc.InviteCode(teacherCtx(f), f.class.ID, false); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "student removed", act: func(t *testing.T, f *fixture) {
			if err := f.w.adminSvc.RemoveStudent(teacherCtx(f), f.owner, f.class.ID, student.ID); err != nil {
				t.Fatal(err)
			}
		}, event: events.StudentRemoved, props: events.Props{"by_role": "teacher"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			owner := w.teacher()
			class := w.classes.add(&model.Class{OwnerID: owner.ID, Name: "Physics 7A",
				StartDate: day("2026-12-01"), EndDate: day("2027-06-30")})
			f := &fixture{w: w, owner: owner, class: class}
			_ = code(f) // a code exists before the action; its own event is not this case's
			r := &recorder{t: t}
			w.classSvc.SetEvents(r)
			w.enrollSvc.SetEvents(r)
			c.act(t, f)
			if c.event == "" {
				if len(r.list) != 0 {
					t.Fatalf("events = %v, want none", r.names())
				}
				return
			}
			e := r.only(t, c.event)
			propsAre(t, e, c.props)
			if c.event != events.ClassCreated && c.event != events.ClassJoinFailed && (e.ClassID == nil || *e.ClassID != class.ID) {
				t.Fatalf("class = %v, want %v", e.ClassID, class.ID)
			}
		})
	}
}

// PRD p.37: a task write records its shape, never its text.
func TestTaskCreatedEvent(t *testing.T) {
	due := day("2026-12-20")
	cases := []struct {
		name  string
		desc  string
		due   *time.Time
		props events.Props
	}{
		{"text only, no due date", "<p>Explain inertia.</p>", nil,
			events.Props{"has_image": false, "has_due_date": false}},
		{"with an image and a due date", `<p>Look.</p><figure><img src="/task-images/x"></figure>`, &due,
			events.Props{"has_image": true, "has_due_date": true}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			owner := w.teacher()
			class := w.classes.add(&model.Class{OwnerID: owner.ID, Name: "Physics 7A",
				StartDate: day("2026-12-01"), EndDate: day("2027-06-30")})
			r := &recorder{t: t}
			w.taskSvc.SetEvents(r)
			desc := c.desc
			task, err := w.taskSvc.Create(context.Background(), owner, class.ID, TaskInput{Title: "Inertia",
				Description: &desc, DueDate: c.due, AgentID: uuid.New()})
			if err != nil {
				t.Fatal(err)
			}
			e := r.only(t, events.TaskCreated)
			propsAre(t, e, c.props)
			if *e.TaskID != task.ID || *e.ClassID != class.ID {
				t.Fatalf("event %+v", e)
			}
		})
	}
}

// PRD p.37: uploads and downloads record the file's type and size bucket,
// never its name.
func TestMaterialEvents(t *testing.T) {
	cases := []struct {
		name  string
		file  string
		size  int
		event string
		props events.Props
	}{
		{"small pdf uploaded", "notes.pdf", 2048, events.MaterialUploaded,
			events.Props{"file_type": "pdf", "size_bucket": "<100KB"}},
		{"larger image downloaded", "diagram.png", 300 << 10, events.MaterialDownloaded,
			events.Props{"file_type": "png", "size_bucket": "100KB-1MB"}},
		{"a refused upload records nothing", "virus.exe", 10, "", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := newMaterialWorld()
			r := &recorder{t: t}
			m.svc.SetEvents(r)
			row, err := up(m.svc, context.Background(), m.owner, m.class.ID, c.file, bytes.Repeat([]byte{1}, c.size))
			if c.event == "" {
				if err == nil || len(r.list) != 0 {
					t.Fatalf("err = %v, events = %v", err, r.names())
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if c.event == events.MaterialDownloaded {
				r.list = nil
				if _, _, err := m.svc.Open(context.Background(), m.owner, row.ID); err != nil {
					t.Fatal(err)
				}
			}
			propsAre(t, r.only(t, c.event), c.props)
		})
	}
}

// PRD p.38: the literacy test's start and submit; a second submit is
// refused and records nothing.
func TestLiteracyTestEvents(t *testing.T) {
	cases := []struct {
		name  string
		steps func(t *testing.T, s *LiteracyTestService, u *model.User)
		want  []string
	}{
		{"start", func(t *testing.T, s *LiteracyTestService, u *model.User) {
			_, err := s.Start(context.Background(), u)
			must(t, err)
		}, []string{events.LiteracyStarted}},
		{"start twice counts once", func(t *testing.T, s *LiteracyTestService, u *model.User) {
			_, err := s.Start(context.Background(), u)
			must(t, err)
			_, err = s.Start(context.Background(), u)
			must(t, err)
		}, []string{events.LiteracyStarted}},
		{"start and submit", func(t *testing.T, s *LiteracyTestService, u *model.User) {
			_, err := s.Start(context.Background(), u)
			must(t, err)
			_, err = s.Submit(context.Background(), u)
			must(t, err)
			_, _ = s.Submit(context.Background(), u)
		}, []string{events.LiteracyStarted, events.LiteracySubmitted}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeTest()
			f.questions = bank()
			s := newTestService(f)
			r := &recorder{t: t}
			s.SetEvents(r)
			c.steps(t, s, testStudent())
			if got := r.names(); len(got) != len(c.want) || (len(got) > 0 && got[len(got)-1] != c.want[len(c.want)-1]) {
				t.Fatalf("events = %v, want %v", got, c.want)
			}
			if last := r.list[len(r.list)-1]; last.Name == events.LiteracySubmitted {
				propsAre(t, last, events.Props{"minutes": 0})
			}
		})
	}
}

// PRD p.38: Settings events carry the provider's type, the test result,
// the names of the fields saved and the prompt's new version.
func TestSettingsEvents(t *testing.T) {
	cases := []struct {
		name    string
		testErr error
		act     func(t *testing.T, f *aiFixture, conn uuid.UUID)
		want    []events.Event
	}{
		{name: "provider tested ok", act: func(t *testing.T, f *aiFixture, conn uuid.UUID) {
			_, err := f.svc.TestConnection(context.Background(), f.admin, conn)
			must(t, err)
		}, want: []events.Event{{Name: events.ProviderTested,
			Properties: events.Props{"provider_type": llm.TypeOpenAI, "result": events.ResultOK}}}},
		{name: "provider test failed", testErr: errors.New("unreachable"), act: func(t *testing.T, f *aiFixture, conn uuid.UUID) {
			_, err := f.svc.TestConnection(context.Background(), f.admin, conn)
			must(t, err)
		}, want: []events.Event{{Name: events.ProviderTested,
			Properties: events.Props{"provider_type": llm.TypeOpenAI, "result": events.ResultFailed}}}},
		{name: "a new prompt is saved as its next version", act: func(t *testing.T, f *aiFixture, _ uuid.UUID) {
			_, err := f.svc.Save(context.Background(), f.admin, SettingsInput{Essay: &PromptInput{Prompt: DefaultEssayPrompt}})
			must(t, err)
		}, want: []events.Event{
			{Name: events.SettingsSaved, Properties: events.Props{"fields_changed": []string{"essay.prompt"}}},
			{Name: events.PromptUpdated, Properties: events.Props{"prompt": "essay", "version": 1}},
		}},
		{name: "a refused save records nothing", act: func(t *testing.T, f *aiFixture, _ uuid.UUID) {
			_, _ = f.svc.Save(context.Background(), f.admin, SettingsInput{ICAP: &PromptInput{Prompt: " "}})
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			f.testErr = c.testErr
			conn := f.add(t, "Main", llm.TypeOpenAI, "sk-original-1234")
			r := &recorder{t: t}
			f.svc.SetEvents(r)
			c.act(t, f, conn.ID)
			if len(r.list) != len(c.want) {
				t.Fatalf("events = %v, want %d", r.names(), len(c.want))
			}
			for i, w := range c.want {
				if r.list[i].Name != w.Name {
					t.Fatalf("event %d = %s, want %s", i, r.list[i].Name, w.Name)
				}
				for k, v := range w.Properties {
					got := r.list[i].Properties[k]
					if l, ok := v.([]string); ok {
						g, _ := got.([]string)
						if len(g) != len(l) || g[0] != l[0] {
							t.Fatalf("%s.%s = %v, want %v", w.Name, k, got, v)
						}
						continue
					}
					if got != v {
						t.Fatalf("%s.%s = %v, want %v", w.Name, k, got, v)
					}
				}
			}
		})
	}
}

// PRD p.38: adding a provider records its type, never its key or name.
func TestProviderAddedEvent(t *testing.T) {
	cases := []struct{ name, typ string }{
		{"OpenAI", llm.TypeOpenAI},
		{"OpenRouter", llm.TypeOpenRouter},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newAIFixture(t)
			r := &recorder{t: t}
			f.svc.SetEvents(r)
			f.add(t, "Main", c.typ, "sk-original-1234")
			propsAre(t, r.only(t, events.ProviderAdded), events.Props{"provider_type": c.typ})
		})
	}
}

// PRD p.38: the worker's job events name the chat's or attempt's student;
// a try that will be retried records nothing.
func TestJobEvents(t *testing.T) {
	queued := clock.Add(-90 * time.Second)
	essayValid := `{"score": 3, "feedback": "Clear."}`
	cases := []struct {
		name    string
		run     func(t *testing.T, r *recorder) uuid.UUID // the student
		event   string
		props   events.Props
		classID bool
	}{
		{name: "classification ready", run: func(t *testing.T, r *recorder) uuid.UUID {
			repo := &fakeICAPRepo{src: icapSource(model.ICAPPending, true)}
			repo.src.Chat.StudentID, repo.src.Chat.AIQueuedAt = uuid.New(), &queued
			repo.src.Task.ClassID = uuid.New()
			svc := NewICAPService(repo, icapTargets(nil), (&fakeModel{replies: []string{validReply}}).call)
			svc.now = func() time.Time { return clock }
			svc.SetEvents(r)
			must(t, svc.Classify(context.Background(), repo.src.Chat.ID, false))
			return repo.src.Chat.StudentID
		}, event: events.ClassificationReady, classID: true,
			props: events.Props{"level": "constructive", "prompt_version": 4, "seconds_since_queued": 90}},
		{name: "classification failed for good", run: func(t *testing.T, r *recorder) uuid.UUID {
			repo := &fakeICAPRepo{src: icapSource(model.ICAPPending, true)}
			repo.src.Chat.StudentID = uuid.New()
			repo.src.Task.ClassID = uuid.New()
			svc := NewICAPService(repo, icapTargets(nil), (&fakeModel{err: errors.New("down")}).call)
			svc.now = func() time.Time { return clock }
			svc.SetEvents(r)
			must(t, svc.Classify(context.Background(), repo.src.Chat.ID, true))
			return repo.src.Chat.StudentID
		}, event: events.ClassificationFailed, classID: true,
			props: events.Props{"attempts": 1, "error_code": model.ICAPErrProvider}},
		{name: "a classification to be retried records nothing", run: func(t *testing.T, r *recorder) uuid.UUID {
			repo := &fakeICAPRepo{src: icapSource(model.ICAPPending, true)}
			svc := NewICAPService(repo, icapTargets(nil), (&fakeModel{err: errors.New("down")}).call)
			svc.SetEvents(r)
			_ = svc.Classify(context.Background(), repo.src.Chat.ID, false)
			return uuid.Nil
		}},
		{name: "essay graded", run: func(t *testing.T, r *recorder) uuid.UUID {
			repo := essayAttempt(nil, nil)
			repo.attempt.StudentID = uuid.New()
			svc := NewEssayGradingService(repo, essayTargets(nil), (&fakeModel{replies: []string{essayValid}}).call)
			svc.now = func() time.Time { return clock }
			svc.SetEvents(r)
			must(t, svc.Grade(context.Background(), repo.answers[1].ID, false))
			return repo.attempt.StudentID
		}, event: events.EssayGraded, props: events.Props{"score": 3, "attempts": 1}},
		{name: "essay grading failed for good", run: func(t *testing.T, r *recorder) uuid.UUID {
			repo := essayAttempt(nil, nil)
			repo.attempt.StudentID = uuid.New()
			svc := NewEssayGradingService(repo, essayTargets(nil), (&fakeModel{err: errors.New("down")}).call)
			svc.now = func() time.Time { return clock }
			svc.SetEvents(r)
			must(t, svc.Grade(context.Background(), repo.answers[1].ID, true))
			return repo.attempt.StudentID
		}, event: events.EssayGradingFailed, props: events.Props{"attempts": 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := &recorder{t: t}
			student := c.run(t, r)
			if c.event == "" {
				if len(r.list) != 0 {
					t.Fatalf("events = %v, want none", r.names())
				}
				return
			}
			e := r.only(t, c.event)
			propsAre(t, e, c.props)
			if e.UserID == nil || *e.UserID != student || e.Role != "student" || (c.classID && e.ClassID == nil) {
				t.Fatalf("event %+v", e)
			}
		})
	}
}

// PRD p.38: a teacher's revision records the level they saw and the new
// one; a refused revision records nothing.
func TestClassificationRevisedEvent(t *testing.T) {
	ten := "Explained it"
	cases := []struct {
		name   string
		status model.ICAPStatus
		level  string
		reason string
		props  events.Props // nil: no event
	}{
		{"over the AI's level", model.ICAPReady, "Interactive", ten,
			events.Props{"from_level": "active", "to_level": "interactive"}},
		{"while Pending", model.ICAPPending, "Passive", ten, events.Props{"to_level": "passive"}},
		{"reason too short", model.ICAPReady, "Active", "Too short", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newReviewFixture(c.status)
			r := &recorder{t: t}
			f.svc.SetEvents(r)
			_, err := f.svc.Revise(context.Background(), f.owner, f.chatID, c.level, c.reason)
			if c.props == nil {
				if err == nil || len(r.list) != 0 {
					t.Fatalf("err = %v, events = %v", err, r.names())
				}
				return
			}
			must(t, err)
			e := r.only(t, events.ClassificationRevised)
			propsAre(t, e, c.props)
			if *e.ClassID != f.classID {
				t.Fatalf("class %v", e.ClassID)
			}
		})
	}
}

// PRD p.37: a chat's start, completion, queueing and the task's end. The
// task end's events are the scheduler's (SC-8), though the worker runs it.
func TestChatEvents(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T, w *chatWorld) []events.Event // wanted, in order (names, trigger and source)
	}{
		{"first start opens a chat", func(t *testing.T, w *chatWorld) []events.Event {
			task := w.task("T", "2026-12-10 23:59")
			_, _, err := w.sessionSvc.Start(context.Background(), w.student, task.ID)
			must(t, err)
			return []events.Event{{Name: events.ChatStarted, Source: events.SourceAPI,
				Properties: events.Props{"task_id": task.ID.String()}}}
		}},
		{"a second start records nothing", func(t *testing.T, w *chatWorld) []events.Event {
			task := w.task("T", "2026-12-10 23:59")
			w.chats.add(w.student.ID, task.ID, true, nil)
			_, _, err := w.sessionSvc.Start(context.Background(), w.student, task.ID)
			must(t, err)
			return nil
		}},
		{"complete task", func(t *testing.T, w *chatWorld) []events.Event {
			task := w.task("T", "2026-12-10 23:59")
			chat := w.chats.add(w.student.ID, task.ID, true, nil)
			_, err := w.sessionSvc.Complete(context.Background(), w.student, chat.ID)
			must(t, err)
			return []events.Event{
				{Name: events.ClassificationQueued, Source: events.SourceAPI,
					Properties: events.Props{"trigger": events.TriggerCompleteTask}},
				{Name: events.TaskCompleted, Source: events.SourceAPI},
			}
		}},
		{"a refused complete records nothing", func(t *testing.T, w *chatWorld) []events.Event {
			task := w.task("T", "2026-12-10 23:59")
			chat := w.chats.add(w.student.ID, task.ID, false, nil)
			_, _ = w.sessionSvc.Complete(context.Background(), w.student, chat.ID)
			return nil
		}},
		{"task end", func(t *testing.T, w *chatWorld) []events.Event {
			task := w.task("T", "2026-12-06 23:59")
			w.chats.add(w.student.ID, task.ID, true, nil)
			_, err := w.ends.Process(context.Background(), task.ID)
			must(t, err)
			return []events.Event{
				{Name: events.ClassificationQueued, Source: events.SourceScheduler,
					Properties: events.Props{"trigger": events.TriggerEndedTaskCheck}},
				{Name: events.TaskEnded, Source: events.SourceScheduler, Properties: events.Props{"chats_locked": 1}},
			}
		}},
		{"a student opens a task", func(t *testing.T, w *chatWorld) []events.Event {
			task := w.task("T", "2026-12-10 23:59")
			_, err := w.taskSvc.Detail(context.Background(), w.student, task.ID)
			must(t, err)
			return []events.Event{{Name: events.TaskOpened, Source: events.SourceAPI,
				Properties: events.Props{"status": string(model.ChatNotStarted)}}}
		}},
		{"a teacher opening a task records nothing", func(t *testing.T, w *chatWorld) []events.Event {
			task := w.task("T", "2026-12-10 23:59")
			_, err := w.taskSvc.Detail(context.Background(), admin, task.ID)
			must(t, err)
			return nil
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newChatWorld()
			r := &recorder{t: t}
			w.sessionSvc.SetEvents(r)
			w.taskSvc.SetEvents(r)
			want := c.run(t, w)
			if len(r.list) != len(want) {
				t.Fatalf("events = %v, want %d", r.names(), len(want))
			}
			for i, x := range want {
				got := r.list[i]
				if got.Name != x.Name || got.Source != x.Source || got.TaskID == nil || got.ClassID == nil ||
					*got.ClassID != w.class.ID {
					t.Fatalf("event %d = %+v, want %s from %s", i, got, x.Name, x.Source)
				}
				for k, v := range x.Properties {
					if got.Properties[k] != v {
						t.Fatalf("%s.%s = %v, want %v", x.Name, k, got.Properties[k], v)
					}
				}
			}
		})
	}
}

// PRD p.37: a turn records the message's length bucket and how the
// tutor's reply ended, never the text.
func TestStreamEvents(t *testing.T) {
	gone := errors.New("client went away")
	cases := []struct {
		name  string
		prov  *scriptProvider
		emit  error // what sending a token to the client returns
		want  []string
		props events.Props // of the last event
	}{
		{"a reply completes", &scriptProvider{tokens: []string{"Hi", " there"}}, nil,
			[]string{events.MessageSent, events.TutorReplyCompleted}, nil},
		{"the provider fails mid-reply", &scriptProvider{tokens: []string{"Hi"}, fail: errors.New("502")}, nil,
			[]string{events.MessageSent, events.TutorReplyFailed}, events.Props{"error_code": events.ReplyProviderError}},
		{"the provider never answers", &scriptProvider{openWait: time.Second}, nil,
			[]string{events.MessageSent, events.TutorReplyFailed}, events.Props{"error_code": events.ReplyTimeout}},
		{"the student leaves", &scriptProvider{tokens: []string{"Hi", " there"}}, gone,
			[]string{events.MessageSent, events.TutorReplyStopped}, events.Props{"error_code": events.ReplyClientGone}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTurnWorld(t, c.prov)
			r := &recorder{t: t}
			w.conv.SetEvents(r)
			s, err := w.conv.StartSessionStream(context.Background(), w.student, w.chat.ID, "Why does it fall?", nil)
			if err == nil {
				_ = s.Run(context.Background(), func(string) error { return c.emit })
			}
			if got := r.names(); len(got) != len(c.want) || got[0] != c.want[0] || got[len(got)-1] != c.want[len(c.want)-1] {
				t.Fatalf("events = %v, want %v", got, c.want)
			}
			propsAre(t, r.list[0], events.Props{"length_bucket": "1-49", "has_image": false})
			last := r.list[len(r.list)-1]
			if c.props != nil {
				propsAre(t, last, c.props)
			} else if _, ok := last.Properties["total_ms"]; !ok {
				t.Fatalf("completed without total_ms: %v", last.Properties)
			}
			if last.TaskID == nil || *last.TaskID != w.chat.TaskID {
				t.Fatalf("task %v", last.TaskID)
			}
		})
	}
}

// PRD p.38: a grader's revision records the score they saw and the new
// one; a refused revision records nothing.
func TestEssayRevisedEvent(t *testing.T) {
	const reason = "Gives two clear reasons."
	grader := user(model.RoleTeacher)
	cases := []struct {
		name  string
		u     *model.User
		essay string
		ai    *int
		score int
		props events.Props // nil: no event
	}{
		{"over the AI's grade", grader, model.EssayAIGraded, iptr(3), 5, events.Props{"from_score": 3, "to_score": 5}},
		{"a failed essay graded by hand", grader, model.EssayFailed, nil, 2, events.Props{"to_score": 2}},
		{"a non-grader is refused", user(model.RoleTeacher), model.EssayAIGraded, iptr(3), 4, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFakeLiteracy()
			f.graders[grader.ID] = true
			id, _, essayID := seedAttempt(f, c.essay, c.ai)
			s := NewLiteracyService(f)
			r := &recorder{t: t}
			s.SetEvents(r)
			_, err := s.Revise(context.Background(), c.u, id, essayID, c.score, reason)
			if c.props == nil {
				if err == nil || len(r.list) != 0 {
					t.Fatalf("err = %v, events = %v", err, r.names())
				}
				return
			}
			must(t, err)
			propsAre(t, r.only(t, events.EssayRevised), c.props)
		})
	}
}

func (u *authUsers) AccountTaken(_ context.Context, email, _ string, _ uuid.UUID) (bool, bool, error) {
	return u.byEmail[email] != nil, false, nil
}

func (u *eventAdminUsers) AccountTaken(context.Context, string, string, uuid.UUID) (bool, bool, error) {
	return false, false, nil
}
