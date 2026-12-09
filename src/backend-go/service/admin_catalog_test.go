package service

import (
	"context"
	"regexp"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func TestClassState(t *testing.T) {
	cases := []struct {
		start, end, want string
	}{
		{"2026-12-08", "2027-01-01", model.ClassUpcoming},
		{"2026-12-07", "2027-01-01", model.ClassActive}, // starts today
		{"2026-01-01", "2026-12-07", model.ClassActive}, // ends today
		{"2026-01-01", "2026-12-06", model.ClassEnded},
	}
	for _, c := range cases {
		if got := model.ClassState(day(c.start), day(c.end), clock); got != c.want {
			t.Errorf("%s..%s: %s, want %s", c.start, c.end, got, c.want)
		}
	}
}

func TestNormalizeInviteCode(t *testing.T) {
	cases := map[string]string{
		"ABCD2345":      "ABCD2345",
		"abcd2345":      "ABCD2345",
		" abcd - 2345 ": "ABCD2345",
		"ABCD234":       "", // 7
		"ABCD23456":     "", // 9
		"ABCD0345":      "", // 0 is not in the alphabet
		"ABCDO345":      "", // nor O
		"ABCD1345":      "", // nor 1
		"ABCDI345":      "", // nor I
		"":              "",
	}
	for in, want := range cases {
		if got := NormalizeInviteCode(in); got != want {
			t.Errorf("NormalizeInviteCode(%q) = %q, want %q", in, got, want)
		}
	}
}

var codeShape = regexp.MustCompile(`^[ABCDEFGHJKLMNPQRSTUVWXYZ2-9]{8}$`)

func TestNewInviteCodeShape(t *testing.T) {
	for range 200 {
		code, err := newInviteCode()
		if err != nil || !codeShape.MatchString(code) {
			t.Fatalf("code %q %v", code, err)
		}
	}
}

func activeClass(w *world) *model.Class {
	return w.classes.add(&model.Class{OwnerID: uuid.New(), Name: "Physics",
		StartDate: day("2026-12-01"), EndDate: day("2027-06-30")})
}

func TestInviteCodeReusesValidCodeUnlessRenewed(t *testing.T) {
	w := newWorld()
	c := activeClass(w)
	old, later := "QWERTY23", clock.Add(5*time.Minute)
	c.InviteCode, c.InviteExpiresAt = &old, &later

	code, exp, err := w.adminSvc.InviteCode(context.Background(), c.ID, false)
	if err != nil || code != old || !exp.Equal(later) {
		t.Fatalf("valid code not reused: %q %v %v", code, exp, err)
	}
	code, exp, err = w.adminSvc.InviteCode(context.Background(), c.ID, true)
	if err != nil || code == old || !codeShape.MatchString(code) {
		t.Fatalf("renewed code %q %v", code, err)
	}
	if !exp.Equal(clock.Add(10 * time.Minute)) {
		t.Fatalf("expiry %v, want 10 minutes (C-2)", exp)
	}
}

func TestInviteCodeReplacesExpiredRetriesClashesRefusesEnded(t *testing.T) {
	w := newWorld()
	c := activeClass(w)
	old, earlier := "QWERTY23", clock.Add(-time.Second)
	c.InviteCode, c.InviteExpiresAt = &old, &earlier
	w.catalog.taken = 2
	code, _, err := w.adminSvc.InviteCode(context.Background(), c.ID, false)
	if err != nil || code == old || *w.classes.byID[c.ID].InviteCode != code {
		t.Fatalf("expired code was not replaced: %q %v", code, err)
	}
	if _, _, err := w.adminSvc.InviteCode(context.Background(), uuid.New(), false); !isValue(err, msgNoClass) {
		t.Fatalf("unknown class: %v", err)
	}
	ended := w.classes.add(&model.Class{Name: "Old", StartDate: day("2026-01-01"), EndDate: day("2026-12-06")})
	if _, _, err := w.adminSvc.InviteCode(context.Background(), ended.ID, false); !isConflict(err) {
		t.Fatalf("ended class: %v", err)
	}
}

func withCode(w *world, code, start, end string, expires time.Time) *model.Class {
	c := w.classes.add(&model.Class{Name: code, StartDate: day(start), EndDate: day(end)})
	c.InviteCode, c.InviteExpiresAt = &code, &expires
	return c
}

func TestClassForInviteCode(t *testing.T) {
	w := newWorld()
	ctx := context.Background()
	valid, gone := clock.Add(time.Minute), clock.Add(-time.Minute)
	active := withCode(w, "ABCD2345", "2026-12-01", "2027-01-01", valid)
	upcoming := withCode(w, "UPCM2345", "2027-01-05", "2027-03-01", valid)
	withCode(w, "GHJK2345", "2026-12-01", "2027-01-01", gone)
	withCode(w, "ENDD2345", "2026-01-01", "2026-12-06", valid)

	if c, err := w.adminSvc.ClassForInviteCode(ctx, "abcd 2345"); err != nil || c.ID != active.ID {
		t.Fatalf("active class: %v %v", c, err)
	}
	if c, err := w.adminSvc.ClassForInviteCode(ctx, "UPCM2345"); err != nil || c.ID != upcoming.ID {
		t.Fatalf("upcoming class (C-4): %v %v", c, err)
	}
	for _, bad := range []string{"GHJK2345", "PQRS2345", "not a code"} {
		if _, err := w.adminSvc.ClassForInviteCode(ctx, bad); !isValue(err, MsgBadInvite) {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := w.adminSvc.ClassForInviteCode(ctx, "ENDD2345"); !isConflict(err) {
		t.Errorf("ended class: %v", err)
	}
}

func TestJoinTwiceIsIgnored(t *testing.T) {
	w := newWorld()
	ctx := context.Background()
	c := activeClass(w)
	s := &model.User{ID: uuid.New(), Role: model.RoleStudent}
	first, created, err := w.enrollSvc.Join(ctx, s, c.ID)
	if err != nil || !created {
		t.Fatalf("first join: %v %v", created, err)
	}
	again, created, err := w.enrollSvc.Join(ctx, s, c.ID)
	if err != nil || created || again.ID != first.ID {
		t.Fatalf("second join: %v %v", created, err)
	}
	if len(w.enrollments.rows) != 1 {
		t.Fatalf("%d enrollments", len(w.enrollments.rows))
	}
}

func TestRemoveStudent(t *testing.T) {
	w := newWorld()
	c := activeClass(w)
	student := uuid.New()
	if err := w.adminSvc.RemoveStudent(context.Background(), c.ID, student); err != nil {
		t.Fatal(err)
	}
	if len(w.catalog.removed) != 1 || w.catalog.removed[0] != student {
		t.Fatalf("removed %v", w.catalog.removed)
	}
	if err := w.adminSvc.RemoveStudent(context.Background(), c.ID, uuid.Nil); !isValue(err, msgNoStudent) {
		t.Fatalf("not enrolled: %v", err)
	}
}
