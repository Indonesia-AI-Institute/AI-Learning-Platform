package service

import (
	"errors"
	"io"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

const (
	lockedUser = `FROM "users" WHERE id = $1 AND is_deleted = false LIMIT $2 FOR UPDATE`
	emailCheck = `WHERE email = $1 AND id <> $2`
	idCheck    = `lower(id_number) = lower($1) AND id <> $2`
)

// person is one stored account, found by every read of a user.
func person(u uuid.UUID, role model.UserRole, status model.UserStatus) []step {
	r := row{"id": u, "full_name": "Ani", "email": "a@x.id", "role": role, "status": status}
	return []step{q(lockedUser, r), q(userByID, r), q(`FROM "users" WHERE email = $1 AND is_deleted`, r)}
}

// Accounts: a failed statement reaches the caller. Creating an account
// hashes a password, which is slow, so those paths share few cases.
func TestAccountDatabaseFailures(t *testing.T) {
	hash := rightHash()
	token, _ := testJWT.CreateAccessToken(idStudent.String(), "student")
	in := RegisterInput{FullName: "Ani", Email: "a@x.id", Password: "right-password-1", Role: model.RoleStudent, IDNumber: ptr("S-1")}
	student := person(idStudent, model.RoleStudent, model.StatusActive)
	pending := person(idStudent, model.RoleStudent, model.StatusPending)
	suspended := person(idStudent, model.RoleStudent, model.StatusSuspended)
	sweep(t, []dbCase{
		{"register", nil, func(r *rig) error { return only(r.auth.Register(bg, in)) }, nil},
		{"sign in", []step{q(`FROM "users" WHERE email = $1`, row{"id": idStudent, "email": "a@x.id", "role": model.RoleStudent,
			"status": model.StatusActive, "hashed_password": hash})}, func(r *rig) error {
			return only2(r.auth.Login(bg, "a@x.id", "right-password-1"))
		}, nil},
		{"change password", student, func(r *rig) error {
			return r.auth.ChangePassword(bg, &model.User{ID: idStudent, HashedPassword: hash}, "right-password-1", "other-password-2")
		}, nil},
		{"sign out", nil, func(r *rig) error { return r.auth.Logout(bg, token) }, nil},
		{"authenticate", student, func(r *rig) error {
			u, claims, refused, err := r.auth.Authenticate(bg, token)
			if err == nil && (u == nil || claims == nil || refused != "") {
				t.Errorf("got %v, %v, %q", u, claims, refused)
			}
			return err
		}, nil},
		{"first admin", nil, func(r *rig) error { return only(r.setup.CreateAdmin(bg, "ABCD-1234", in)) }, nil},

		{"approve", pending, func(r *rig) error { return only(r.users.ApproveAs(bg, admin, idStudent, nil)) }, nil},
		{"approve as a teacher", pending, func(r *rig) error {
			return only(r.users.ApproveAs(bg, admin, idStudent, ptr(model.RoleTeacher)))
		}, nil},
		{"reject", pending, func(r *rig) error { return only(r.users.Reject(bg, admin, idStudent)) }, nil},
		{"suspend", student, func(r *rig) error { return only(r.users.Suspend(bg, admin, idStudent)) }, nil},
		{"reactivate", suspended, func(r *rig) error { return only(r.users.Reactivate(bg, admin, idStudent)) }, nil},
		{"change role", student, func(r *rig) error { return only(r.users.ChangeRole(bg, admin, idStudent, model.RoleTeacher)) }, nil},
		{"edit", student, func(r *rig) error {
			return only(r.users.Edit(bg, idStudent, EditInput{FullName: "Ani B", Email: "b@x.id", IDNumber: "S-2"}))
		}, nil},
		{"reset password", student, func(r *rig) error { return only2(r.users.ResetPassword(bg, admin, idStudent)) }, nil},
		{"dry run of an import", nil, func(r *rig) error {
			return only(r.users.ImportValidate(bg, importHeader+"Budi,budi@school.sch.id,2024-1,student\n"))
		}, nil},
	})
}

// What the account calls refuse, on a real repository.
func TestAccountRefusals(t *testing.T) {
	hash := rightHash()
	in := RegisterInput{FullName: "Ani", Email: "a@x.id", Password: "right-password-1", Role: model.RoleStudent, IDNumber: ptr("S-1")}
	insertTaken := x(`INSERT INTO "users"`, 0).Fails(dbtest.ErrDuplicate)
	created := q(`SELECT EXISTS`, row{"exists": true})
	fresh := q(`SELECT EXISTS`, row{"exists": false})
	register := func(r *rig) error { return only(r.auth.Register(bg, in)) }
	first := func(r *rig) error { return only(r.setup.CreateAdmin(bg, "abcd1234", in)) }
	account := func(more ...step) []step {
		return append(more, person(idStudent, model.RoleStudent, model.StatusActive)...)
	}
	edit := func(r *rig) error {
		return only(r.users.Edit(bg, idStudent, EditInput{FullName: "Ani B", Email: "b@x.id", IDNumber: "S-2"}))
	}
	refuse(t, []refusal{
		{"email and ID taken", []step{n(emailCheck, 1), n(idCheck, 1)}, register, takenIs("email", "id_number")},
		{"the ID taken by a second tab", []step{insertTaken, n(idCheck, 0).Once(), n(idCheck, 1)}, register, takenIs("id_number")},
		{"taken by an account that is gone again", []step{insertTaken}, register, takenIs("email")},

		{"setup is done", []step{created}, first, conflictIs("Setup is already complete.")},
		{"a wrong setup code", []step{fresh}, func(r *rig) error { return only(r.setup.CreateAdmin(bg, "WRONG", in)) }, deniedIs("Invalid setup code.")},
		{"two first admins at once", []step{fresh.Once(), created}, first, conflictIs("Setup is already complete.")},
		{"the first admin's email taken", []step{fresh, n(emailCheck, 1)}, first, takenIs("email")},
		{"the first admin's email taken at once", []step{fresh, insertTaken, n(emailCheck, 0).Once(), n(emailCheck, 1)}, first, takenIs("email")},

		{"wrong current password", nil, func(r *rig) error {
			return r.auth.ChangePassword(bg, &model.User{HashedPassword: hash}, "wrong", "other-password-2")
		}, valueIs("Current password is incorrect.")},
		{"the same new password", nil, func(r *rig) error {
			return r.auth.ChangePassword(bg, &model.User{HashedPassword: hash}, "right-password-1", "right-password-1")
		}, valueIs("New password must be different from the current password.")},
		{"sign in to a deleted account", []step{q(`FROM "users" WHERE email = $1`, row{"id": idStudent, "is_deleted": true, "hashed_password": hash})},
			func(r *rig) error { return only2(r.auth.Login(bg, "a@x.id", "right-password-1")) }, valueIs("User account is inactive")},

		{"suspend the last admin", append([]step{n(`SELECT count(*) FROM "users" WHERE role = $1`, 0)}, person(idStudent, model.RoleAdmin, model.StatusActive)...),
			func(r *rig) error { return only(r.users.Suspend(bg, admin, idStudent)) }, conflictIs("You cannot suspend the last active admin.")},
		{"reject an active account", account(), func(r *rig) error { return only(r.users.Reject(bg, admin, idStudent)) },
			conflictIs("Cannot reject a user who is active.")},
		{"edit a missing account", nil, edit, valueIs("User not found.")},
		{"edit an account deleted meanwhile", account(x(`UPDATE "users" SET "email"`, 0)), edit, valueIs("User not found.")},
		{"edit into an email taken meanwhile", account(x(`UPDATE "users" SET "email"`, 0).Fails(dbtest.ErrDuplicate)), edit, takenIs("email")},
		{"reset one's own password", nil, func(r *rig) error { return only2(r.users.ResetPassword(bg, admin, admin.ID)) },
			conflictIs("Use change password for your own account.")},
		{"reset a missing account", nil, func(r *rig) error { return only2(r.users.ResetPassword(bg, admin, idStudent)) }, valueIs("User not found.")},
		{"change one's own role in the database", append([]step{}, person(admin.ID, model.RoleAdmin, model.StatusActive)...), func(r *rig) error {
			return only(r.users.ChangeRole(bg, &model.User{ID: admin.ID, Role: model.RoleTeacher}, admin.ID, model.RoleTeacher))
		}, conflictIs("You cannot change the role of your own account.")},
	})
}

// Without a random source no password is hashed or made up: the call fails.
func TestPasswordsNeedRandom(t *testing.T) {
	hash := rightHash()
	withoutRandom(t)
	in := RegisterInput{FullName: "Ani", Email: "a@x.id", Password: "right-password-1", Role: model.RoleStudent}
	failed := func(err error) bool { return err != nil }
	student := person(idStudent, model.RoleStudent, model.StatusActive)
	refuse(t, []refusal{
		{"register", nil, func(r *rig) error { return only(r.auth.Register(bg, in)) }, failed},
		{"change password", nil, func(r *rig) error {
			return r.auth.ChangePassword(bg, &model.User{HashedPassword: hash}, "right-password-1", "other-password-2")
		}, failed},
		{"first admin", nil, func(r *rig) error { return only(r.setup.CreateAdmin(bg, "ABCD-1234", in)) }, failed},
		{"a generated setup code", nil, func(r *rig) error { return only(NewSetupService(nil, "")) }, failed},
		{"add a user with a password", nil, func(r *rig) error { return only2(r.users.Create(bg, in)) }, failed},
		{"add a user without one", nil, func(r *rig) error {
			return only2(r.users.Create(bg, RegisterInput{FullName: "Ani", Email: "a@x.id", Role: model.RoleStudent}))
		}, failed},
		{"reset", student, func(r *rig) error { return only2(r.users.ResetPassword(bg, admin, idStudent)) }, failed},
	})
}

// Salts come from the random source, so a reset can fail after the
// temporary password was made: nothing is stored then.
func TestResetNeedsRandomForTheHash(t *testing.T) {
	for _, c := range []struct {
		name  string
		bytes int64
	}{{"enough for the password only", 12}} {
		t.Run(c.name, func(t *testing.T) {
			w := dbtest.NewWorld(person(idStudent, model.RoleStudent, model.StatusActive)...)
			r := newRig(t, w.DB)
			limitRandom(t, c.bytes)
			if _, _, err := r.users.ResetPassword(bg, admin, idStudent); err == nil || w.Sent(`UPDATE "users"`) != 0 {
				t.Fatalf("err %v after\n%v", err, w.Log())
			}
		})
	}
}

// Who a token stands for, and why one is refused.
func TestAuthenticate(t *testing.T) {
	sign := func(subject string) string {
		tok, _ := testJWT.CreateAccessToken(subject, "student")
		return tok
	}
	const gone = "User not found or inactive"
	for _, c := range []struct {
		name, token string
		steps       []step
		want        string
	}{
		{"no token", "", nil, "Not authenticated"},
		{"signed out", sign(idStudent.String()), []step{n(`FROM "token_blacklist"`, 1)}, "Token has been revoked"},
		{"not a token", "abc", nil, "Invalid or expired token"},
		{"a token without a subject", sign(""), nil, "Invalid token payload"},
		{"a subject that is no account ID", sign("7"), nil, gone},
		{"a missing account", sign(idStudent.String()), nil, gone},
		{"a deleted account", sign(idStudent.String()), []step{q(userByID, row{"id": idStudent, "is_deleted": true})}, gone},
		{"an account", sign(idStudent.String()), person(idStudent, model.RoleStudent, model.StatusActive), ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			u, _, refused, err := newRig(t, dbtest.NewWorld(c.steps...).DB).auth.Authenticate(bg, c.token)
			if err != nil || refused != c.want || (u != nil) != (c.want == "") {
				t.Fatalf("got %v, %q, %v; want %q", u, refused, err, c.want)
			}
		})
	}
}

// Signing out always blacklists the token; what it cannot read of it is
// only missing from the event.
func TestLogoutOfUnreadableTokens(t *testing.T) {
	raw, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{"sub": idStudent.String(), "type": "access", "exp": 4102444800}).SignedString([]byte("secret"))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, token string }{{"not a token", "abc"}, {"no issue time", raw}} {
		t.Run(c.name, func(t *testing.T) {
			w := dbtest.NewWorld()
			r := newRig(t, w.DB)
			if err := r.auth.Logout(bg, c.token); err != nil || w.Sent(`INSERT INTO "token_blacklist"`) != 1 || len(r.events.list) != 0 {
				t.Fatalf("err %v, events %v, sent\n%v", err, r.events.names(), w.Log())
			}
		})
	}
}

// The Users page: rows, one account's detail, and the counts above it.
func TestUserPageDatabaseFailures(t *testing.T) {
	counts := q(`SELECT role, status, count(*) AS n FROM "users"`,
		row{"role": model.RoleStudent, "status": model.StatusPending, "n": 1}, row{"role": model.RoleStudent, "status": model.StatusActive, "n": 2},
		row{"role": model.RoleTeacher, "status": model.StatusActive, "n": 3}, row{"role": model.RoleAdmin, "status": model.StatusActive, "n": 4},
		row{"role": model.RoleStudent, "status": model.StatusRejected, "n": 5}, row{"role": model.RoleTeacher, "status": model.StatusSuspended, "n": 6})
	changed := row{"id": idStudent, "full_name": "Ani", "role": model.RoleStudent, "status": model.StatusActive, "status_changed_by": admin.ID}
	sweep(t, []dbCase{
		{"rows", []step{q(`FROM "users" WHERE is_deleted = false`, userRow)}, func(r *rig) error {
			return only(r.users.ListRows(bg, repository.UserFilter{}, 0, 10))
		}, nil},
		{"a student's detail", []step{q(userByID, changed), q(`WHERE s.student_id = $1 ORDER BY s.updated_at`, row{"session_id": idChat, "messages": 2})},
			func(r *rig) error {
				d, err := r.users.Detail(bg, admin, idStudent)
				if err == nil && len(d.RecentChats) != 1 {
					t.Errorf("chats %v", d.RecentChats)
				}
				return err
			}, nil},
		{"an admin's detail", append([]step{counts}, person(idOther, model.RoleAdmin, model.StatusActive)...),
			func(r *rig) error { return only(r.users.Detail(bg, admin, idOther)) }, nil},
		{"counts", []step{counts, n(`SELECT count(*) FROM "classes"`, 9)}, func(r *rig) error {
			got, err := r.users.Summary(bg)
			want := model.UserSummary{Pending: 1, Active: 9, Students: 2, Teachers: 3, Admins: 4, Rejected: 5, Suspended: 6, Classes: 9}
			if err == nil && got != want {
				t.Errorf("summary %+v, want %+v", got, want)
			}
			return err
		}, nil},
	})
}

// The three dashboards.
func TestDashboardDatabaseFailures(t *testing.T) {
	sweep(t, []dbCase{
		{"admin", []step{
			q(`SELECT start_date, end_date FROM "classes"`, row{"start_date": day("2026-12-01"), "end_date": day("2027-01-31")}),
			q(`ORDER BY a.submitted_at DESC, a.id LIMIT $1`, row{"attempt_id": idAttempt, "student_id": idStudent, "submitted_at": clock}),
		}, func(r *rig) error { return only(r.admins.Dashboard(bg)) }, nil},
		{"teacher", nil, func(r *rig) error { return only(r.teachers.Dashboard(bg, budi)) }, nil},
		{"student", nil, func(r *rig) error { return only(r.students.Dashboard(bg, ani)) }, nil},
	})
}

// Percentages of a score without points, and shares that add up to 100.
func TestPercentEdges(t *testing.T) {
	for _, c := range []struct {
		name   string
		counts []int64
		want   []int
	}{
		{"nothing counted", []int64{0, 0, 0}, []int{0, 0, 0}},
		{"the largest rest is rounded up", []int64{1, 0, 2, 0}, []int{33, 0, 67, 0}},
		{"thirds", []int64{1, 1, 1}, []int{34, 33, 33}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := wholePercents(c.counts); !equal(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
	if got := literacyPercent(3, 0); got != nil {
		t.Fatalf("a test without points scores %d%%", *got)
	}
}

// Each error says its message, and nothing else.
func TestErrorMessages(t *testing.T) {
	status := func(s model.UserStatus) *AccountStatusError { return &AccountStatusError{Status: s} }
	for _, c := range []struct {
		name string
		err  error
		want string
	}{
		{"value", valueErr("v"), "v"},
		{"permission", permissionErr("p"), "p"},
		{"conflict", conflictErr("c"), "c"},
		{"unavailable", unavailableErr("u"), "u"},
		{"no field", FieldErrors{}, ""},
		{"a field", FieldErrors{{Field: "email", Msg: MsgTaken}, {Field: "id_number", Msg: MsgTaken}}, "email: " + MsgTaken},
		{"pending", status(model.StatusPending), "Your account is waiting for admin approval."},
		{"rejected", status(model.StatusRejected), "Your account request was not approved."},
		{"suspended", status(model.StatusSuspended), "Your account has been suspended."},
		{"another status", status("GONE"), "Your account is not active."},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.err.Error() != c.want {
				t.Fatalf("got %q, want %q", c.err, c.want)
			}
		})
	}
	for _, c := range []struct {
		name string
		err  error
		code string
	}{
		{"an account status", errors.Join(io.EOF, status(model.StatusPending)), "account_pending"},
		{"another error", io.EOF, ""},
	} {
		t.Run("status of "+c.name, func(t *testing.T) {
			if e, ok := IsAccountStatusError(c.err); ok != (c.code != "") || (ok && e.Code() != c.code) {
				t.Fatalf("got %v, %v", e, ok)
			}
		})
	}
}
