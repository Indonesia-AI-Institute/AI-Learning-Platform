package model

import (
	"testing"
	"time"
)

func TestClassState(t *testing.T) {
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		now  time.Time
		want string
	}{
		// 9 Dec 16:59 UTC is still 9 Dec 23:59 in Jakarta.
		{time.Date(2026, 12, 9, 16, 59, 0, 0, time.UTC), ClassUpcoming},
		// 9 Dec 17:00 UTC is 10 Dec 00:00 in Jakarta: the start date.
		{time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC), ClassActive},
		{time.Date(2026, 12, 20, 16, 59, 0, 0, time.UTC), ClassActive},
		{time.Date(2026, 12, 20, 17, 0, 0, 0, time.UTC), ClassEnded},
	}
	for _, c := range cases {
		if got := ClassState(start, end, c.now); got != c.want {
			t.Errorf("ClassState at %s = %s, want %s", c.now, got, c.want)
		}
	}
}

func TestManages(t *testing.T) {
	owner := &User{Role: RoleTeacher}
	other := &User{Role: RoleTeacher}
	admin := &User{Role: RoleAdmin}
	student := &User{Role: RoleStudent}
	c := &Class{OwnerID: owner.ID}
	owner.ID = c.OwnerID
	other.ID[0] = 1
	if !owner.Manages(c) || other.Manages(c) || !admin.Manages(c) || student.Manages(c) || admin.Manages(nil) {
		t.Fatal("Manages: owner and admin only")
	}
}
