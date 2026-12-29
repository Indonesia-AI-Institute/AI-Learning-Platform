package repository

import (
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	. "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func userRow(id uuid.UUID, role model.UserRole, status model.UserStatus) Row {
	return Row{"id": id, "full_name": "Ani", "role": role, "status": status}
}

type userView struct {
	ID     uuid.UUID
	Role   model.UserRole
	Status model.UserStatus
}

func viewUser(u *model.User) any {
	if u == nil {
		return nil
	}
	return userView{u.ID, u.Role, u.Status}
}

func TestUserReads(t *testing.T) {
	active, teacher := model.StatusActive, model.RoleTeacher
	ani := userRow(u1, teacher, active)
	view := userView{u1, teacher, active}
	users := func(l []model.User) any {
		return views(l, func(u model.User) userView { return userView{u.ID, u.Role, u.Status} })
	}
	runRepo(t, []repoCase{
		{"get", []Step{Q(`FROM "users" WHERE id = $1 LIMIT $2`, ani).With(u1, 1)},
			func(db *gorm.DB) (any, error) { u, err := NewUserRepository(db).Get(bg, u1); return viewUser(u), err }, view, nil},
		{"get, no such user", []Step{Q(`FROM "users" WHERE id = $1`)},
			func(db *gorm.DB) (any, error) { u, err := NewUserRepository(db).Get(bg, u1); return viewUser(u), err }, nil, nil},
		{"by email skips deleted accounts", []Step{Q(`FROM "users" WHERE email = $1 AND is_deleted = false`, ani).With("a@x.id", 1)},
			func(db *gorm.DB) (any, error) {
				u, err := NewUserRepository(db).GetByEmail(bg, "a@x.id")
				return viewUser(u), err
			}, view, nil},
		{"list without a filter", []Step{Q(`FROM "users" WHERE is_deleted = false ORDER BY created_at DESC,id LIMIT $1`, ani).With(0)},
			func(db *gorm.DB) (any, error) {
				l, err := NewUserRepository(db).List(bg, UserFilter{}, -1, -1)
				return users(l), err
			}, []userView{view}, nil},
		{"list by status, role and an escaped search", []Step{
			Q(`WHERE is_deleted = false AND status = $1 AND role = $2 AND (lower(full_name) LIKE $3 … LIKE $4 … LIKE $5`, ani).
				With(active, teacher, `%50\%\_a%`, `%50\%\_a%`, `%50\%\_a%`, 10, 20)},
			func(db *gorm.DB) (any, error) {
				l, err := NewUserRepository(db).List(bg, UserFilter{Status: &active, Role: &teacher, Query: " 50%_A "}, 20, 10)
				return users(l), err
			}, []userView{view}, nil},
		{"count by role and status", []Step{Q(`SELECT role, status, count(*) AS n FROM "users" WHERE is_deleted = false GROUP BY role, status`,
			Row{"role": teacher, "status": active, "n": 4})},
			func(db *gorm.DB) (any, error) { return NewUserRepository(db).CountByRoleAndStatus(bg) },
			[]RoleStatusCount{{teacher, active, 4}}, nil},
		{"an admin exists", []Step{Q(`SELECT EXISTS (SELECT 1 FROM users WHERE role = $1`, Row{"exists": true}).With(model.RoleAdmin)},
			func(db *gorm.DB) (any, error) { return NewUserRepository(db).AdminExists(bg) }, true, nil},
	})
}

func TestUserWrites(t *testing.T) {
	student, active := model.RoleStudent, model.StatusActive
	runRepo(t, []repoCase{
		{"create", Committed(X(`INSERT INTO "users"`, 1)),
			func(db *gorm.DB) (any, error) { return nil, NewUserRepository(db).Create(bg, &model.User{ID: u1}) }, nil, nil},
		{"update reloads the user", append(Committed(X(`UPDATE "users" SET "full_name"=$1,"updated_at"=$2 WHERE id = $3`, 1).With("Budi", Any, u1)),
			Q(`FROM "users" WHERE id = $1`, userRow(u1, student, active))),
			func(db *gorm.DB) (any, error) {
				u := &model.User{ID: u1}
				err := NewUserRepository(db).Update(bg, u, map[string]any{"full_name": "Budi"})
				return viewUser(u), err
			}, userView{u1, student, active}, nil},
		{"edit account", append(Committed(X(`UPDATE "users" SET "email"=$1,"full_name"=$2,"id_number"=$3,"updated_at"=$4 WHERE id = $5 AND is_deleted = false`, 1).
			With("b@x.id", "Budi", "S-2", Any, u1)), Q(`FROM "users" WHERE id = $1`, userRow(u1, student, active))),
			func(db *gorm.DB) (any, error) {
				u, err := NewUserRepository(db).EditAccount(bg, u1, "Budi", "b@x.id", "S-2")
				return viewUser(u), err
			}, userView{u1, student, active}, nil},
		{"edit account, gone", Committed(X(`UPDATE "users"`, 0)),
			func(db *gorm.DB) (any, error) {
				u, err := NewUserRepository(db).EditAccount(bg, u1, "Budi", "b@x.id", "S-2")
				return viewUser(u), err
			}, nil, ErrUserNotFound},
		{"edit account, email taken", Undone(X(`UPDATE "users"`, 0).Fails(ErrDuplicate)),
			func(db *gorm.DB) (any, error) {
				u, err := NewUserRepository(db).EditAccount(bg, u1, "Budi", "b@x.id", "S-2")
				return viewUser(u), err
			}, nil, gorm.ErrDuplicatedKey},
	})
}

func TestCreateFirstAdmin(t *testing.T) {
	lock := X(adminLock, 0)
	none, some := Q(`SELECT EXISTS`, Row{"exists": false}), Q(`SELECT EXISTS`, Row{"exists": true})
	call := func(db *gorm.DB) (any, error) {
		return nil, NewUserRepository(db).CreateFirstAdmin(bg, &model.User{ID: u1, Role: model.RoleAdmin})
	}
	runRepo(t, []repoCase{
		{"the first admin", Committed(lock, none, X(`INSERT INTO "users"`, 1)), call, nil, nil},
		{"an admin already exists", Undone(lock, some), call, nil, ErrSetupComplete},
		{"the email is taken", Undone(lock, none, X(`INSERT INTO "users"`, 0).Fails(ErrDuplicate)), call, nil, ErrDuplicateEmail},
	})
}

const selectForUpdate = `FROM "users" WHERE id = $1 AND is_deleted = false LIMIT $2 FOR UPDATE`

func TestChangeStatusAndRole(t *testing.T) {
	admin, teacher, student := model.RoleAdmin, model.RoleTeacher, model.RoleStudent
	pending, active, suspended := model.StatusPending, model.StatusActive, model.StatusSuspended
	lock := X(adminLock, 0)
	found := func(role model.UserRole, st model.UserStatus) Step { return Q(selectForUpdate, userRow(u1, role, st)) }
	otherAdmins := func(n int64) Step {
		return N(`SELECT count(*) FROM "users" WHERE role = $1 AND status = $2 AND is_deleted = false AND id <> $3`, n)
	}
	owned := func(names ...string) Step {
		rows := make([]Row, len(names))
		for i, n := range names {
			rows[i] = Row{"name": n}
		}
		return Q(`SELECT "name" FROM "classes" WHERE owner_id = $1 ORDER BY created_at, id`, rows...)
	}
	data := func(classes, enrollments, chats int64) []Step {
		return []Step{N(`SELECT count(*) FROM "classes" WHERE owner_id = $1`, classes),
			N(`SELECT count(*) FROM "enrollments" WHERE student_id = $1`, enrollments), N(`count(DISTINCT t.class_id)`, chats)}
	}
	reload := func(role model.UserRole, st model.UserStatus) Step {
		return Q(`FROM "users" WHERE id = $1 LIMIT`, userRow(u1, role, st))
	}
	change := func(from, to model.UserStatus, role *model.UserRole) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			u, err := NewUserRepository(db).ChangeStatusAndRole(bg, u1, []model.UserStatus{from}, to, role, u2)
			return viewUser(u), err
		}
	}
	runRepo(t, []repoCase{
		{"approve writes who and when", Committed(lock, found(student, pending),
			X(`UPDATE "users" SET "status"=$1,"status_changed_at"=$2,"status_changed_by"=$3,"updated_at"=$4 WHERE id = $5`, 1).
				With(active, Any, u2, Any, u1), reload(student, active)),
			func(db *gorm.DB) (any, error) {
				u, err := NewUserRepository(db).ChangeStatus(bg, u1, []model.UserStatus{pending}, active, u2)
				return viewUser(u), err
			}, userView{u1, student, active}, nil},
		{"approve with another role (R-7)", Committed(append(append([]Step{lock, found(student, pending)}, data(0, 0, 0)...),
			X(`UPDATE "users" SET "role"=$1,"status"=$2`, 1).With(teacher, active, Any, u2, Any, u1), reload(teacher, active))...),
			change(pending, active, &teacher), userView{u1, teacher, active}, nil},
		{"suspend an admin while another remains (R-1)", Committed(lock, found(admin, active), otherAdmins(1),
			X(`UPDATE "users"`, 1), reload(admin, suspended)), change(active, suspended, nil), userView{u1, admin, suspended}, nil},
		{"suspend a teacher without classes (R-3)", Committed(lock, found(teacher, active), owned(),
			X(`UPDATE "users"`, 1), reload(teacher, suspended)), change(active, suspended, nil), userView{u1, teacher, suspended}, nil},
		{"no such user", Undone(lock, Q(selectForUpdate)), change(pending, active, nil), nil, ErrUserNotFound},
		{"the last admin stays (R-1)", Undone(lock, found(admin, active), otherAdmins(0)), change(active, suspended, nil), nil, ErrLastAdmin},
	})

	for _, c := range []struct {
		name  string
		steps []Step
		to    model.UserStatus
		role  *model.UserRole
		want  string
	}{
		{"wrong current status", []Step{lock, found(student, active)}, active, nil, "user is active"},
		{"a teacher who owns classes (R-3)", []Step{lock, found(teacher, pending), owned("7A", "7B")}, suspended, nil,
			"2 classes are still owned by this teacher"},
		{"a new role with chats", append([]Step{lock, found(student, pending)}, data(0, 0, 3)...), active, &teacher,
			"3 chats still reference this user"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := change(pending, c.to, c.role)(Open(t, Undone(c.steps...)...)); err == nil || err.Error() != c.want {
				t.Fatalf("error = %v, want %q", err, c.want)
			}
		})
	}
}

func TestChangeRole(t *testing.T) {
	admin, teacher, student := model.RoleAdmin, model.RoleTeacher, model.RoleStudent
	active := model.StatusActive
	lock := X(adminLock, 0)
	found := func(role model.UserRole) Step { return Q(selectForUpdate, userRow(u1, role, active)) }
	free := []Step{N(`FROM "classes"`, 0), N(`FROM "enrollments"`, 0), N(`count(DISTINCT t.class_id)`, 0)}
	others := func(n int64) Step { return N(`SELECT count(*) FROM "users" WHERE role = $1`, n) }
	change := func(to model.UserRole, by uuid.UUID) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			u, err := NewUserRepository(db).ChangeRole(bg, u1, to, by)
			return viewUser(u), err
		}
	}
	runRepo(t, []repoCase{
		{"student to teacher", Committed(append(append([]Step{lock, found(student)}, free...),
			X(`UPDATE "users" SET "role"=$1,"updated_at"=$2 WHERE id = $3`, 1).With(teacher, Any, u1),
			Q(`FROM "users" WHERE id = $1`, userRow(u1, teacher, active)))...), change(teacher, u2), userView{u1, teacher, active}, nil},
		{"admin to teacher while another admin remains", Committed(append(append([]Step{lock, found(admin), others(1)}, free...),
			X(`UPDATE "users"`, 1), Q(`FROM "users" WHERE id = $1`, userRow(u1, teacher, active)))...),
			change(teacher, u2), userView{u1, teacher, active}, nil},
		{"the same role writes nothing", Committed(lock, found(teacher)), change(teacher, u1), userView{u1, teacher, active}, nil},
		{"no such user", Undone(lock, Q(selectForUpdate)), change(teacher, u2), nil, ErrUserNotFound},
		{"an admin's own role", Undone(lock, found(admin)), change(teacher, u1), nil, ErrSelfRoleChange},
		{"the last admin", Undone(lock, found(admin), others(0)), change(teacher, u2), nil, ErrLastAdmin},
	})
}

func TestAdminRowsAndTaken(t *testing.T) {
	last := at
	runRepo(t, []repoCase{
		{"aggregates per user", []Step{
			Q(`SELECT user_id, max(created_at) AS last_active FROM "session_analytics" WHERE user_id IN ($1,$2)`, Row{"user_id": u1, "last_active": at}),
			Q(`SELECT owner_id AS user_id, count(id) AS n FROM "classes"`, Row{"user_id": u2, "n": 3}),
			Q(`FROM "enrollments" JOIN classes … ORDER BY classes.name`, Row{"user_id": u1, "name": "7A"}, Row{"user_id": u1, "name": "7B"})},
			func(db *gorm.DB) (any, error) { return NewUserRepository(db).AdminRows(bg, []uuid.UUID{u1, u2}) },
			map[uuid.UUID]AdminRowData{u1: {ClassNames: []string{"7A", "7B"}, LastActive: &last}, u2: {ClassCount: 3}}, nil},
		{"no users, no query", nil,
			func(db *gorm.DB) (any, error) { return NewUserRepository(db).AdminRows(bg, nil) }, map[uuid.UUID]AdminRowData{}, nil},
		{"taken emails and ID numbers", []Step{
			Q(`SELECT "email" FROM "users" WHERE email IN ($1,$2)`, Row{"email": "a@x.id"}),
			Q(`SELECT lower(id_number) FROM "users" WHERE lower(id_number) IN ($1)`, Row{"lower": "s-1"}).With("s-1")},
			func(db *gorm.DB) (any, error) {
				return NewUserRepository(db).Taken(bg, []string{"a@x.id", "b@x.id"}, []string{"S-1"})
			}, TakenUsers{map[string]bool{"a@x.id": true}, map[string]bool{"s-1": true}}, nil},
		{"nothing to look up", nil,
			func(db *gorm.DB) (any, error) { return NewUserRepository(db).Taken(bg, nil, nil) },
			TakenUsers{map[string]bool{}, map[string]bool{}}, nil},
		{"account taken by email and ID", []Step{N(`WHERE email = $1 AND id <> $2`, 1), N(`lower(id_number) = lower($1) AND id <> $2`, 1)},
			func(db *gorm.DB) (any, error) {
				e, id, err := NewUserRepository(db).AccountTaken(bg, "a@x.id", "S-1", u1)
				return [2]bool{e, id}, err
			}, [2]bool{true, true}, nil},
		{"an empty ID number is never taken", []Step{N(`WHERE email = $1`, 0)},
			func(db *gorm.DB) (any, error) {
				e, id, err := NewUserRepository(db).AccountTaken(bg, "a@x.id", " ", u1)
				return [2]bool{e, id}, err
			}, [2]bool{false, false}, nil},
		{"token revoked", []Step{N(`FROM "token_blacklist" WHERE token = $1`, 1)},
			func(db *gorm.DB) (any, error) { return NewTokenBlacklistRepository(db).IsBlacklisted(bg, "t") }, true, nil},
		{"revoke twice is no error", Committed(X(`INSERT INTO "token_blacklist" … ON CONFLICT DO NOTHING`, 0)),
			func(db *gorm.DB) (any, error) { return nil, NewTokenBlacklistRepository(db).Add(bg, "t") }, nil, nil},
	})
}
