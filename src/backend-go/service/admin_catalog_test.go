package service

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// TestClassState checks PRD p.6: the state comes from the dates on the
// school day.
func TestClassState(t *testing.T) {
	cases := []struct {
		name, start, end, want string
	}{
		{"starts tomorrow", "2026-12-08", "2027-01-01", model.ClassUpcoming},
		{"starts today", "2026-12-07", "2027-01-01", model.ClassActive},
		{"ends today", "2026-01-01", "2026-12-07", model.ClassActive},
		{"ended yesterday", "2026-01-01", "2026-12-06", model.ClassEnded},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := model.ClassState(day(c.start), day(c.end), clock); got != c.want {
				t.Fatalf("%s..%s: %s, want %s", c.start, c.end, got, c.want)
			}
		})
	}
}

// TestNormalizeInviteCode checks PRD C-1: 8 characters, no 0/O/1/I, any
// case and spacing.
func TestNormalizeInviteCode(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"exact", "ABCD2345", "ABCD2345"},
		{"lower case", "abcd2345", "ABCD2345"},
		{"spaces and dash", " abcd - 2345 ", "ABCD2345"},
		{"7 characters", "ABCD234", ""},
		{"9 characters", "ABCD23456", ""},
		{"zero", "ABCD0345", ""},
		{"letter O", "ABCDO345", ""},
		{"one", "ABCD1345", ""},
		{"letter I", "ABCDI345", ""},
		{"empty", "", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := NormalizeInviteCode(c.in); got != c.want {
				t.Fatalf("NormalizeInviteCode(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

var codeShape = regexp.MustCompile(`^[ABCDEFGHJKLMNPQRSTUVWXYZ2-9]{8}$`)

// TestNewInviteCodeShape: every new code has the PRD C-1 shape.
func TestNewInviteCodeShape(t *testing.T) {
	cases := []struct {
		name  string
		draws int
	}{
		{"one code", 1},
		{"many codes", 200},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			for range c.draws {
				code, err := newInviteCode()
				if err != nil || !codeShape.MatchString(code) {
					t.Fatalf("code %q %v", code, err)
				}
			}
		})
	}
}

func activeClass(w *world) *model.Class {
	return w.classes.add(&model.Class{OwnerID: uuid.New(), Name: "Physics",
		StartDate: day("2026-12-01"), EndDate: day("2027-06-30")})
}

// TestInviteCode checks PRD C-2 and C-3: a valid code is reused unless
// renewed; an expired one is replaced (retrying clashes); a new code
// lasts 10 minutes; an unknown class is refused, an Ended one gets none.
func TestInviteCode(t *testing.T) {
	old := "QWERTY23"
	cases := []struct {
		name    string
		expires time.Duration // of the stored code, from clock
		renew   bool
		clashes int
		class   func(w *world) uuid.UUID
		check   func(t *testing.T, w *world, id uuid.UUID, code string, exp time.Time, err error)
	}{
		{"valid code reused", 5 * time.Minute, false, 0, nil,
			func(t *testing.T, _ *world, _ uuid.UUID, code string, exp time.Time, err error) {
				if err != nil || code != old || !exp.Equal(clock.Add(5*time.Minute)) {
					t.Fatalf("code %q exp %v err %v", code, exp, err)
				}
			}},
		{"renew makes a new 10-minute code", 5 * time.Minute, true, 0, nil,
			func(t *testing.T, _ *world, _ uuid.UUID, code string, exp time.Time, err error) {
				if err != nil || code == old || !codeShape.MatchString(code) || !exp.Equal(clock.Add(10*time.Minute)) {
					t.Fatalf("code %q exp %v err %v", code, exp, err)
				}
			}},
		{"expired code replaced after clashes", -time.Second, false, 2, nil,
			func(t *testing.T, w *world, id uuid.UUID, code string, _ time.Time, err error) {
				if err != nil || code == old || *w.classes.byID[id].InviteCode != code {
					t.Fatalf("code %q err %v", code, err)
				}
			}},
		{"unknown class", time.Minute, false, 0, func(*world) uuid.UUID { return uuid.New() },
			func(t *testing.T, _ *world, _ uuid.UUID, _ string, _ time.Time, err error) {
				if !isValue(err, msgNoClass) {
					t.Fatalf("err %v", err)
				}
			}},
		{"ended class", time.Minute, false, 0,
			func(w *world) uuid.UUID {
				return w.classes.add(&model.Class{Name: "Old", StartDate: day("2026-01-01"), EndDate: day("2026-12-06")}).ID
			},
			func(t *testing.T, _ *world, _ uuid.UUID, _ string, _ time.Time, err error) {
				if !isConflict(err) {
					t.Fatalf("err %v", err)
				}
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			k := activeClass(w)
			exp := clock.Add(c.expires)
			code := old
			k.InviteCode, k.InviteExpiresAt = &code, &exp
			w.catalog.taken = c.clashes
			id := k.ID
			if c.class != nil {
				id = c.class(w)
			}
			got, gotExp, err := w.adminSvc.InviteCode(context.Background(), id, c.renew)
			c.check(t, w, id, got, gotExp, err)
		})
	}
}

func withCode(w *world, code, start, end string, expires time.Time) *model.Class {
	c := w.classes.add(&model.Class{Name: code, StartDate: day(start), EndDate: day(end)})
	c.InviteCode, c.InviteExpiresAt = &code, &expires
	return c
}

// TestClassForInviteCode checks PRD C-4 and SS-1: a valid code opens an
// Upcoming or Active class; an expired, unknown or malformed code does
// not; an Ended class refuses.
func TestClassForInviteCode(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string // the class's code; "" when refused
		check func(err error) bool
	}{
		{"active class, any case and spacing", "abcd 2345", "ABCD2345", nil},
		{"upcoming class (C-4)", "UPCM2345", "UPCM2345", nil},
		{"expired code", "GHJK2345", "", func(err error) bool { return isValue(err, MsgBadInvite) }},
		{"unknown code", "PQRS2345", "", func(err error) bool { return isValue(err, MsgBadInvite) }},
		{"not a code", "not a code", "", func(err error) bool { return isValue(err, MsgBadInvite) }},
		{"ended class", "ENDD2345", "", isConflict},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			valid, gone := clock.Add(time.Minute), clock.Add(-time.Minute)
			byCode := map[string]*model.Class{
				"ABCD2345": withCode(w, "ABCD2345", "2026-12-01", "2027-01-01", valid),
				"UPCM2345": withCode(w, "UPCM2345", "2027-01-05", "2027-03-01", valid),
			}
			withCode(w, "GHJK2345", "2026-12-01", "2027-01-01", gone)
			withCode(w, "ENDD2345", "2026-01-01", "2026-12-06", valid)
			k, err := w.adminSvc.ClassForInviteCode(context.Background(), c.input)
			if c.want != "" {
				if err != nil || k.ID != byCode[c.want].ID {
					t.Fatalf("class %v err %v", k, err)
				}
				return
			}
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
		})
	}
}

// TestJoinTwiceIsIgnored checks PRD C-4: joining again returns the same
// enrollment.
func TestJoinTwiceIsIgnored(t *testing.T) {
	cases := []struct {
		name  string
		joins int
	}{
		{"once", 1},
		{"twice", 2},
		{"three times", 3},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			k := activeClass(w)
			s := &model.User{ID: uuid.New(), Role: model.RoleStudent}
			var firstID uuid.UUID
			for i := range c.joins {
				e, created, err := w.enrollSvc.Join(context.Background(), s, k.ID)
				if err != nil || created != (i == 0) {
					t.Fatalf("join %d: created %v err %v", i+1, created, err)
				}
				if i == 0 {
					firstID = e.ID
				} else if e.ID != firstID {
					t.Fatalf("join %d returned another enrollment", i+1)
				}
			}
			if len(w.enrollments.rows) != 1 {
				t.Fatalf("%d enrollments", len(w.enrollments.rows))
			}
		})
	}
}

// TestRemoveStudent checks PRD T-6, TS-7: an enrolled student is removed;
// one who is not enrolled is refused.
func TestRemoveStudent(t *testing.T) {
	enrolled := uuid.New()
	cases := []struct {
		name    string
		student uuid.UUID
		wantErr string
	}{
		{"enrolled student", enrolled, ""},
		{"not enrolled", uuid.Nil, msgNoStudent},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			k := activeClass(w)
			err := w.adminSvc.RemoveStudent(context.Background(), admin, k.ID, c.student)
			if c.wantErr != "" {
				if !isValue(err, c.wantErr) || len(w.catalog.removed) != 0 {
					t.Fatalf("err %v removed %v", err, w.catalog.removed)
				}
				return
			}
			if err != nil || len(w.catalog.removed) != 1 || w.catalog.removed[0] != c.student {
				t.Fatalf("err %v removed %v", err, w.catalog.removed)
			}
		})
	}
}

// Classes lists every stored class (the filter is the SQL's job).
func (f *fakeCatalog) Classes(_ context.Context, _ repository.ClassFilter) ([]repository.ClassRow, error) {
	var out []repository.ClassRow
	for id, c := range f.classes.byID {
		out = append(out, repository.ClassRow{ID: id, Name: c.Name, OwnerID: c.OwnerID})
	}
	return out, nil
}

// TestSchoolClasses checks PRD T-1: a teacher sees every class in the
// school, not only their own; students do not get the list.
func TestSchoolClasses(t *testing.T) {
	student := &model.User{ID: uuid.New(), Role: model.RoleStudent, Status: model.StatusActive}
	cases := []struct {
		name      string
		user      func(w *world) *model.User
		wantCount int
		wantErr   bool
	}{
		{"teacher sees all classes", func(w *world) *model.User { return w.teacher() }, 2, false},
		{"admin sees all classes", func(*world) *model.User { return admin }, 2, false},
		{"student refused", func(*world) *model.User { return student }, 0, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			w.classes.add(&model.Class{OwnerID: w.teacher().ID, Name: "Physics"})
			w.classes.add(&model.Class{OwnerID: w.teacher().ID, Name: "Biology"})
			rows, err := w.adminSvc.SchoolClasses(context.Background(), c.user(w), "", "")
			if c.wantErr != isPermission(err) || (!c.wantErr && err != nil) {
				t.Fatalf("err %v", err)
			}
			if len(rows) != c.wantCount {
				t.Fatalf("%d classes, want %d", len(rows), c.wantCount)
			}
		})
	}
}

// TestOwnInviteCode checks PRD T-2 and TS-3 (D-018 Q-4): the owner and an
// admin get a class's code; another teacher does not.
func TestOwnInviteCode(t *testing.T) {
	cases := []struct {
		name    string
		user    func(w *world, owner *model.User) *model.User
		wantErr bool
	}{
		{"owner", func(_ *world, owner *model.User) *model.User { return owner }, false},
		{"admin", func(*world, *model.User) *model.User { return admin }, false},
		{"another teacher", func(w *world, _ *model.User) *model.User { return w.teacher() }, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			owner := w.teacher()
			k := w.classes.add(&model.Class{OwnerID: owner.ID, Name: "Physics", StartDate: day("2026-12-01"), EndDate: day("2027-06-30")})
			code, _, err := w.adminSvc.OwnInviteCode(context.Background(), c.user(w, owner), k.ID, false)
			if c.wantErr {
				if !isPermission(err) || code != "" {
					t.Fatalf("code %q err %v, want a refusal", code, err)
				}
				return
			}
			if err != nil || len(code) != InviteCodeLength {
				t.Fatalf("code %q err %v", code, err)
			}
		})
	}
}

// TestManagedClass checks the class detail's owner routes (WP-8, D-030,
// PRD T-5..T-11 and OTHER): the owner and an admin, never another teacher.
func TestManagedClass(t *testing.T) {
	cases := []struct {
		name    string
		user    func(w *world, owner *model.User) *model.User
		class   func(k *model.Class) uuid.UUID
		wantErr func(error) bool
	}{
		{"owner", func(_ *world, owner *model.User) *model.User { return owner }, func(k *model.Class) uuid.UUID { return k.ID }, noErr},
		{"admin", func(*world, *model.User) *model.User { return admin }, func(k *model.Class) uuid.UUID { return k.ID }, noErr},
		{"another teacher", func(w *world, _ *model.User) *model.User { return w.teacher() },
			func(k *model.Class) uuid.UUID { return k.ID }, isPermissionWith("Access denied.")},
		{"unknown class", func(_ *world, owner *model.User) *model.User { return owner },
			func(*model.Class) uuid.UUID { return uuid.New() }, valueIs(msgNoClass)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newWorld()
			owner := w.teacher()
			k := w.classes.add(&model.Class{OwnerID: owner.ID, Name: "Physics", StartDate: day("2026-12-01"), EndDate: day("2027-06-30")})
			row, err := w.adminSvc.ManagedClass(context.Background(), c.user(w, owner), c.class(k))
			if !c.wantErr(err) {
				t.Fatalf("err = %v", err)
			}
			if err == nil && row.ID != k.ID {
				t.Fatalf("row %v", row)
			}
		})
	}
}
