package service

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// editUsers is a users table for Edit and create: accounts by ID, the
// taken check done like the unique indexes (ID number without case), and
// an optional race where the insert or update hits the index anyway.
type editUsers struct {
	repository.UserRepository
	byID    map[uuid.UUID]*model.User
	race    *model.User // appears between the check and the write
	edits   int
	created int
}

func (u *editUsers) Get(_ context.Context, id uuid.UUID) (*model.User, error) { return u.byID[id], nil }

func (u *editUsers) AccountTaken(_ context.Context, email, id string, except uuid.UUID) (bool, bool, error) {
	var e, i bool
	for _, x := range u.byID {
		if x.ID == except {
			continue
		}
		e = e || x.Email == email
		i = i || (id != "" && x.IDNumber != nil && strings.EqualFold(*x.IDNumber, id))
	}
	return e, i, nil
}

func (u *editUsers) hitRace() bool {
	if u.race == nil {
		return false
	}
	u.byID[u.race.ID], u.race = u.race, nil
	return true
}

func (u *editUsers) EditAccount(_ context.Context, id uuid.UUID, name, email, idNumber string) (*model.User, error) {
	if u.hitRace() {
		return nil, gorm.ErrDuplicatedKey
	}
	x, ok := u.byID[id]
	if !ok {
		return nil, repository.ErrUserNotFound
	}
	u.edits++
	x.FullName, x.Email, x.IDNumber = name, email, &idNumber
	return x, nil
}

func (u *editUsers) Create(_ context.Context, x *model.User) error {
	if u.hitRace() {
		return gorm.ErrDuplicatedKey
	}
	u.created++
	u.byID[x.ID] = x
	return nil
}

func account(name, email, id string) *model.User {
	return &model.User{ID: uuid.New(), FullName: name, Email: email, IDNumber: ptr(id), Role: model.RoleStudent,
		Status: model.StatusActive}
}

// wantFields asserts err is FieldErrors naming exactly these fields, each
// with the PRD's text.
func wantFields(t *testing.T, err error, fields ...string) {
	t.Helper()
	fe, ok := IsFieldErrors(err)
	if len(fields) == 0 {
		if err != nil {
			t.Fatalf("unexpected error %v", err)
		}
		return
	}
	if !ok {
		t.Fatalf("error %v, want field errors on %v", err, fields)
	}
	var got []string
	for _, f := range fe {
		if f.Msg != MsgTaken {
			t.Fatalf("message %q, want %q", f.Msg, MsgTaken)
		}
		got = append(got, f.Field)
	}
	if !reflect.DeepEqual(got, fields) {
		t.Fatalf("fields %v, want %v", got, fields)
	}
}

// A-3, AS-1 (D-043 Q-b): an admin edits a name, email and ID number; a
// value another account has is refused under its field, ID numbers
// without case; nothing changed writes nothing.
func TestEditUser(t *testing.T) {
	cases := []struct {
		name      string
		in        EditInput
		race      *model.User
		missing   bool
		wantField []string
		wantEdits int
		wantErr   string
	}{
		{name: "new name", in: EditInput{"Sari Dewi", "sari@x.id", "S-1"}, wantEdits: 1},
		{name: "nothing changed writes nothing", in: EditInput{"Sari", "sari@x.id", "S-1"}},
		{name: "own ID in another case", in: EditInput{"Sari", "sari@x.id", "s-1"}, wantEdits: 1},
		{name: "email taken", in: EditInput{"Sari", "budi@x.id", "S-1"}, wantField: []string{"email"}},
		{name: "ID taken, other case", in: EditInput{"Sari", "sari@x.id", "b-1"}, wantField: []string{"id_number"}},
		{name: "both taken", in: EditInput{"Sari", "budi@x.id", "B-1"}, wantField: []string{"email", "id_number"}},
		{name: "taken in a race: the index refuses, the field says why",
			in: EditInput{"Sari", "sari@x.id", "N-9"}, race: account("Nia", "nia@x.id", "n-9"), wantField: []string{"id_number"}},
		{name: "unknown user", in: EditInput{"X Y", "x@x.id", "X-1"}, missing: true, wantErr: "User not found."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			sari, budi := account("Sari", "sari@x.id", "S-1"), account("Budi", "budi@x.id", "B-1")
			users := &editUsers{byID: map[uuid.UUID]*model.User{sari.ID: sari, budi.ID: budi}, race: c.race}
			id := sari.ID
			if c.missing {
				id = uuid.New()
			}
			_, err := NewUserAdminService(users, nil, nil, nil).Edit(context.Background(), id, c.in)
			switch {
			case c.wantErr != "":
				if ve, ok := IsValueError(err); !ok || ve.Msg != c.wantErr {
					t.Fatalf("error %v, want %q", err, c.wantErr)
				}
			default:
				wantFields(t, err, c.wantField...)
			}
			if users.edits != c.wantEdits {
				t.Fatalf("%d edits written, want %d", users.edits, c.wantEdits)
			}
		})
	}
}

// AS-1: creating an account (admin form, self-registration) with a taken
// email or ID number is refused under the field and creates nothing.
func TestCreateTakenFields(t *testing.T) {
	type create func(*editUsers, RegisterInput) error
	admin := func(u *editUsers, in RegisterInput) error {
		_, _, err := NewUserAdminService(u, nil, nil, nil).Create(context.Background(), in)
		return err
	}
	register := func(u *editUsers, in RegisterInput) error {
		_, err := NewAuthService(u, nil, nil).Register(context.Background(), in)
		return err
	}
	cases := []struct {
		name      string
		email, id string
		race      *model.User
		wantField []string
	}{
		{name: "free", email: "new@x.id", id: "N-1"},
		{name: "email taken", email: "budi@x.id", id: "N-1", wantField: []string{"email"}},
		{name: "ID taken, other case", email: "new@x.id", id: "b-1", wantField: []string{"id_number"}},
		{name: "both taken", email: "budi@x.id", id: "B-1", wantField: []string{"email", "id_number"}},
		{name: "race on the email", email: "new@x.id", id: "N-1", race: account("Other", "new@x.id", "O-1"),
			wantField: []string{"email"}},
	}
	for _, route := range []struct {
		name string
		call create
	}{{"admin create", admin}, {"self-registration", register}} {
		for _, c := range cases {
			t.Run(route.name+": "+c.name, func(t *testing.T) {
				t.Parallel() // hashing is slow
				budi := account("Budi", "budi@x.id", "B-1")
				users := &editUsers{byID: map[uuid.UUID]*model.User{budi.ID: budi}, race: c.race}
				err := route.call(users, RegisterInput{FullName: "New One", Email: c.email, Password: "secret123",
					Role: model.RoleStudent, IDNumber: ptr(c.id)})
				wantFields(t, err, c.wantField...)
				if want := map[bool]int{true: 0, false: 1}[len(c.wantField) > 0]; users.created != want {
					t.Fatalf("%d accounts created, want %d", users.created, want)
				}
			})
		}
	}
}

// ownsNamedUsers refuses a suspension the way the repository does for a
// teacher who owns these classes.
type ownsNamedUsers struct {
	repository.UserRepository
	names []string
}

func (u ownsNamedUsers) ChangeStatus(context.Context, uuid.UUID, []model.UserStatus, model.UserStatus, uuid.UUID) (*model.User, error) {
	return nil, &repository.OwnsClassesError{N: int64(len(u.names)), Names: u.names}
}

// AS-3: the refusal names the classes, five at most, then "and N more".
func TestSuspendListsClasses(t *testing.T) {
	cases := []struct {
		name  string
		names []string
		want  string
	}{
		{"one", []string{"Math 7A"}, "This teacher still owns 1 class: Math 7A. Reassign them to another teacher first."},
		{"two", []string{"Math 7A", "Physics"}, "This teacher still owns 2 classes: Math 7A, Physics. Reassign"},
		{"seven", []string{"A", "B", "C", "D", "E", "F", "G"}, "owns 7 classes: A, B, C, D, E and 2 more. Reassign"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := NewUserAdminService(ownsNamedUsers{names: c.names}, nil, nil, nil).
				Suspend(context.Background(), activeAdmin(), uuid.New())
			if msg := conflict(t, err); !strings.Contains(msg, c.want) {
				t.Fatalf("message %q lacks %q", msg, c.want)
			}
		})
	}
}

// PRD p.4 (FIELDS), D-043: the role lock's refusal, one sentence per kind
// of class data.
func TestRoleLockMessage(t *testing.T) {
	cases := []struct {
		name string
		e    repository.RoleDataError
		want string
	}{
		{"classes", repository.RoleDataError{Kind: repository.RoleDataClasses, N: 2},
			"The role cannot change: this user has data in a class (2 classes owned)."},
		{"enrollments", repository.RoleDataError{Kind: repository.RoleDataEnrollments, N: 1},
			"The role cannot change: this user has data in a class (enrolled in 1 class)."},
		{"chats", repository.RoleDataError{Kind: repository.RoleDataChats, N: 3},
			"The role cannot change: this user has data in a class (chats in 3 classes)."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := roleDataMessage(&c.e); got != c.want {
				t.Fatalf("got %q, want %q", got, c.want)
			}
		})
	}
}
