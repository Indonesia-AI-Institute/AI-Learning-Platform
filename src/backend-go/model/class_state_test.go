package model

import (
	"testing"
	"time"
)

// TestClassState checks rule 8: the state comes from the dates on the
// school day in Jakarta (UTC+7).
func TestClassState(t *testing.T) {
	start := time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{"9 Dec 23:59 WIB is before the start", time.Date(2026, 12, 9, 16, 59, 0, 0, time.UTC), ClassUpcoming},
		{"10 Dec 00:00 WIB is the start date", time.Date(2026, 12, 9, 17, 0, 0, 0, time.UTC), ClassActive},
		{"20 Dec 23:59 WIB is still the end date", time.Date(2026, 12, 20, 16, 59, 0, 0, time.UTC), ClassActive},
		{"21 Dec 00:00 WIB is after the end", time.Date(2026, 12, 20, 17, 0, 0, 0, time.UTC), ClassEnded},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ClassState(start, end, c.now); got != c.want {
				t.Fatalf("ClassState at %s = %s, want %s", c.now, got, c.want)
			}
		})
	}
}

// TestManages: a class is managed by its owner and by admins only.
func TestManages(t *testing.T) {
	owner := &User{Role: RoleTeacher}
	owner.ID[0] = 2
	other := &User{Role: RoleTeacher}
	other.ID[0] = 1
	c := &Class{OwnerID: owner.ID}
	cases := []struct {
		name  string
		user  *User
		class *Class
		want  bool
	}{
		{"owner", owner, c, true},
		{"another teacher", other, c, false},
		{"admin", &User{Role: RoleAdmin}, c, true},
		{"student", &User{Role: RoleStudent}, c, false},
		{"admin, no class", &User{Role: RoleAdmin}, nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.user.Manages(tc.class); got != tc.want {
				t.Fatalf("Manages = %v, want %v", got, tc.want)
			}
		})
	}
}
