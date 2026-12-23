package migrations_test

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"github.com/pressly/goose/v3"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/migrations"
)

// upTo applies the embedded files up to version v.
func upTo(t *testing.T, db *sql.DB, v int64) {
	t.Helper()
	p := provider(t, db)
	if _, err := p.UpTo(context.Background(), v); err != nil {
		t.Fatalf("UpTo(%d): %v", v, err)
	}
}

func provider(t *testing.T, db *sql.DB) *goose.Provider {
	t.Helper()
	p, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files(),
		goose.WithDisableGlobalRegistry(true))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func userWithID(id, idNumber, created string) string {
	num := "NULL"
	if idNumber != "<null>" {
		num = "'" + idNumber + "'"
	}
	return "INSERT INTO users (id, full_name, email, hashed_password, role, is_deleted, status, id_number, created_at) " +
		"VALUES ('" + id + "', 'U', '" + id + "@x.id', 'h', 'STUDENT', false, 'ACTIVE', " + num + ", '" + created + "')"
}

// TestIDNumberUnique: 00003 renames later duplicates (case ignored), turns
// an empty ID into NULL, then enforces uniqueness; Down drops the index.
func TestIDNumberUnique(t *testing.T) {
	const (
		u1 = "00000000-0000-4000-8000-0000000000a1"
		u2 = "00000000-0000-4000-8000-0000000000a2"
		u3 = "00000000-0000-4000-8000-0000000000a3"
		u4 = "00000000-0000-4000-8000-0000000000a4"
		u5 = "00000000-0000-4000-8000-0000000000a5"
		u6 = "00000000-0000-4000-8000-0000000000a6"
	)
	long := strings.Repeat("x", 32)
	db := testDB(t)
	upTo(t, db, 2)
	exec(t, db,
		userWithID(u1, "123456", "2026-01-01"),
		userWithID(u3, "123456", "2026-03-01"),
		userWithID(u2, "123456", "2026-02-01"),
		userWithID(u4, "abc-1", "2026-01-01"),
		userWithID(u5, "ABC-1", "2026-02-01"),
		userWithID(u6, long, "2026-01-01"),
		userWithID("00000000-0000-4000-8000-0000000000a7", long, "2026-02-01"),
		userWithID("00000000-0000-4000-8000-0000000000a8", " ", "2026-01-01"),
	)
	upTo(t, db, 3)
	cases := []struct{ name, id, want string }{
		{"oldest keeps its ID", u1, "123456"},
		{"second oldest gets -2", u2, "123456-2"},
		{"third gets -3", u3, "123456-3"},
		{"case is ignored: the older keeps it", u4, "abc-1"},
		{"case is ignored: the newer is renamed", u5, "ABC-1-2"},
		{"a 32-character ID is cut to fit the suffix", "00000000-0000-4000-8000-0000000000a7", long[:30] + "-2"},
		{"an empty ID becomes NULL", "00000000-0000-4000-8000-0000000000a8", "<null>"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := one(t, db, "SELECT id_number FROM users WHERE id = '"+c.id+"'"); got != c.want {
				t.Fatalf("id_number = %q, want %q", got, c.want)
			}
		})
	}
	t.Run("a new duplicate is refused, case ignored", func(t *testing.T) {
		if _, err := db.Exec(userWithID("00000000-0000-4000-8000-0000000000a9", "abc-1-2", "2026-04-01")); err == nil {
			t.Fatal("insert of a taken ID number succeeded")
		}
	})
	t.Run("several NULLs are allowed", func(t *testing.T) {
		exec(t, db, userWithID("00000000-0000-4000-8000-0000000000aa", "<null>", "2026-04-01"))
	})
	t.Run("down drops the index", func(t *testing.T) {
		if _, err := provider(t, db).DownTo(context.Background(), 2); err != nil {
			t.Fatal(err)
		}
		if got := one(t, db, "SELECT to_regclass('public.uq_users_id_number')::text"); got != "<null>" {
			t.Fatalf("index still there: %s", got)
		}
	})
}

// TestAgentNamesUnique: 00004 refuses to run over duplicates and, once
// applied, keeps names unique per visibility.
func TestAgentNamesUnique(t *testing.T) {
	agent := func(id, name, owner string, shared bool) string {
		o, s := "NULL", "true"
		if !shared {
			o, s = "'"+owner+"'", "false"
		}
		return "INSERT INTO tutor_agents (id, name, persona, owner_id, is_shared) VALUES ('" + id + "', '" +
			name + "', 'p', " + o + ", " + s + ")"
	}
	const (
		t1 = "00000000-0000-4000-8000-0000000000b1"
		t2 = "00000000-0000-4000-8000-0000000000b2"
	)
	users := []string{user(t1, "TEACHER"), user(t2, "TEACHER")}

	t.Run("duplicates stop the migration with their names", func(t *testing.T) {
		db := testDB(t)
		upTo(t, db, 3)
		exec(t, db, users...)
		exec(t, db,
			agent("00000000-0000-4000-8000-0000000000c1", "Coach", t1, false),
			agent("00000000-0000-4000-8000-0000000000c2", " coach ", t1, false),
		)
		_, err := provider(t, db).UpTo(context.Background(), 4)
		if err == nil || !strings.Contains(err.Error(), "not unique per visibility") {
			t.Fatalf("UpTo(4) error = %v, want the duplicate refusal", err)
		}
	})

	db := testDB(t)
	upTo(t, db, 3)
	exec(t, db, users...)
	exec(t, db,
		agent("00000000-0000-4000-8000-0000000000d1", "Coach", t1, false),
		agent("00000000-0000-4000-8000-0000000000d2", "Coach", t2, false),
		agent("00000000-0000-4000-8000-0000000000d3", "Coach", "", true),
	)
	upTo(t, db, 4)
	cases := []struct {
		name    string
		insert  string
		wantErr bool
	}{
		{"same Private name, same owner, other case", agent("00000000-0000-4000-8000-0000000000e1", "COACH ", t1, false), true},
		{"same Shared name, other case", agent("00000000-0000-4000-8000-0000000000e2", "coach", "", true), true},
		{"new Private name", agent("00000000-0000-4000-8000-0000000000e3", "Coach (2)", t1, false), false},
		{"new Shared name", agent("00000000-0000-4000-8000-0000000000e4", "Helper", "", true), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := db.Exec(c.insert)
			if (err != nil) != c.wantErr {
				t.Fatalf("insert error = %v, want error %v", err, c.wantErr)
			}
		})
	}
}

// TestDefaultTutorPrompt: 00005 rewrites the seeded default agent to the
// PRD's guiding style, leaves an edited one alone, and Down undoes only
// its own text.
func TestDefaultTutorPrompt(t *testing.T) {
	const seededStart = "You are an expert AI tutor."
	const newStart = "You are a patient AI tutor for school students."
	cases := []struct {
		name     string
		edit     string
		wantUp   string
		wantDown string
	}{
		{"seeded text is rewritten", "", newStart, seededStart},
		{"edited persona is kept", "UPDATE tutor_agents SET persona = 'Mine' WHERE is_default", "Mine", "Mine"},
		{"extra guardrails keep it", "UPDATE tutor_agents SET guardrails = 'G' WHERE is_default", seededStart, seededStart},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := testDB(t)
			upTo(t, db, 4)
			if c.edit != "" {
				exec(t, db, c.edit)
			}
			upTo(t, db, 5)
			persona := func() string {
				return one(t, db, "SELECT persona FROM tutor_agents WHERE is_default")
			}
			if got := persona(); !strings.HasPrefix(got, c.wantUp) {
				t.Fatalf("after up persona starts %q, want %q", firstLine(got), c.wantUp)
			}
			if strings.HasPrefix(c.wantUp, newStart) {
				if got := one(t, db, "SELECT description FROM tutor_agents WHERE is_default"); !strings.Contains(got, "questions and hints") {
					t.Fatalf("description not rewritten: %q", got)
				}
			}
			if _, err := provider(t, db).DownTo(context.Background(), 4); err != nil {
				t.Fatal(err)
			}
			if got := persona(); !strings.HasPrefix(got, c.wantDown) {
				t.Fatalf("after down persona starts %q, want %q", firstLine(got), c.wantDown)
			}
		})
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// TestNoticesReachTheLog: a database opened with Open hands 00003's NOTICE
// lines to the callback, one per suffixed ID, so `migrate` can log them;
// a plain sql.Open("pgx") would drop them.
func TestNoticesReachTheLog(t *testing.T) {
	const (
		a = "00000000-0000-4000-8000-0000000000b1"
		b = "00000000-0000-4000-8000-0000000000b2"
		c = "00000000-0000-4000-8000-0000000000b3"
	)
	plain := testDB(t)
	upTo(t, plain, 2)
	exec(t, plain,
		userWithID(a, "777", "2026-01-01"),
		userWithID(b, "777", "2026-02-01"),
		userWithID(c, "778", "2026-01-01"),
	)
	var notices []string
	db, err := migrations.Open(testDSN(t), func(msg string) { notices = append(notices, msg) })
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := migrations.Run(context.Background(), db); err != nil {
		t.Fatal(err)
	}
	var renames []string
	for _, n := range notices {
		if strings.HasPrefix(n, "duplicate ID number") {
			renames = append(renames, n)
		}
	}
	cases := []struct {
		name string
		ok   bool
	}{
		{"one notice per suffixed ID", len(renames) == 1},
		{"it names the user and the new ID", len(renames) == 1 && strings.Contains(renames[0], b) && strings.Contains(renames[0], "777-2")},
		{"no notice for the kept ID", len(renames) == 1 && !strings.Contains(renames[0], a)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.ok {
				t.Fatalf("notices = %q", notices)
			}
		})
	}
}
