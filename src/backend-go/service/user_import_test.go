package service

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// The header every fixture starts with. Line 1 is the header, so the
// first data row is line 2: the numbers an admin reads in the preview
// are the ones their spreadsheet shows.
const importHeader = "full_name,email,id,role\n"

// rowsAtCap is a file of exactly ImportMaxRows good rows.
func rowsAtCap() string {
	var b strings.Builder
	b.WriteString(importHeader)
	for i := 0; i < ImportMaxRows; i++ {
		fmt.Fprintf(&b, "Student %d,s%d@school.sch.id,2024-%d,student\n", i, i, i)
	}
	return b.String()
}

// A file is parsed into rows numbered by their spreadsheet line (the
// header is line 1). What Excel and hand edits add (a UTF-8 BOM, CRLF,
// header capitals and spaces, blank trailing rows) is not a problem; a
// bad row is that row's problem only, with a message saying what to
// change; a duplicate inside the file names the line it collides with,
// comparing normalized emails.
func TestParseImportCSVAccepts(t *testing.T) {
	cases := []struct {
		name         string
		csv          string
		wantCount    int
		wantRows     []ImportRow // checked in full when set
		wantProblems []string    // one per row when set
	}{
		{
			name: "columns, both roles, quoted comma",
			csv: importHeader + "Budi Santoso,budi@school.sch.id,2024-1,student\n" +
				"\"Sari, S.Pd.\",sari@school.sch.id,T-7,TEACHER\n",
			wantCount: 2,
			wantRows: []ImportRow{
				{Line: 2, FullName: "Budi Santoso", Email: "budi@school.sch.id", IDNumber: "2024-1", Role: model.RoleStudent},
				{Line: 3, FullName: "Sari, S.Pd.", Email: "sari@school.sch.id", IDNumber: "T-7", Role: model.RoleTeacher},
			},
		},
		{"UTF-8 BOM from Excel", "\ufeff" + importHeader + "Budi,budi@school.sch.id,2024-1,student\n", 1, nil, []string{""}},
		{
			name:      "CRLF line endings",
			csv:       "full_name,email,id,role\r\nBudi,budi@school.sch.id,2024-1,student\r\n",
			wantCount: 1,
			wantRows:  []ImportRow{{Line: 2, FullName: "Budi", Email: "budi@school.sch.id", IDNumber: "2024-1", Role: model.RoleStudent}},
		},
		{"header capitals and spaces", " Full_Name , EMAIL ,Id, Role \nBudi,budi@school.sch.id,2024-1,student\n", 1, nil, []string{""}},
		{"blank trailing rows ignored", importHeader + "Budi,budi@school.sch.id,2024-1,student\n,,,\n\n", 1, nil, []string{""}},
		{"exactly the row cap", rowsAtCap(), ImportMaxRows, nil, nil},
		{
			name: "bad rows marked, the file kept",
			csv: importHeader +
				"Budi,budi@school.sch.id,2024-1,student\n" +
				",blank@school.sch.id,2024-2,student\n" +
				"No Email,,2024-3,student\n" +
				"Bad Email,not-an-email,2024-4,student\n" +
				"Wants Admin,admin@school.sch.id,2024-5,admin\n" +
				"Odd Role,odd@school.sch.id,2024-6,guru\n" +
				"No Role,norole@school.sch.id,2024-7,\n" +
				"No ID,noid@school.sch.id,,student\n",
			wantCount: 8,
			wantProblems: []string{
				"",
				"Full name is required.",
				"Email is required.",
				"An email address must have an @-sign.",
				"Admin accounts cannot be created by import. Create them one at a time.",
				`Role must be teacher or student, not "guru".`,
				"Role is required: use teacher or student.",
				"ID number is required.",
			},
		},
		{
			name: "duplicates within the file",
			csv: importHeader +
				"Budi,budi@school.sch.id,2024-1,student\n" +
				"Budi Again,budi@school.sch.id,2024-2,student\n" +
				"Sari,sari@school.sch.id,2024-1,teacher\n",
			wantCount: 3,
			wantProblems: []string{
				"",
				"Duplicate email in this file (first used on line 2).",
				"Duplicate ID number in this file (first used on line 2).",
			},
		},
		{
			name: "optional password column (D-021)",
			csv: "full_name,email,id,role,password\n" +
				"Budi,budi@school.sch.id,2024-1,student,kelas7a2026\n" +
				"Sari,sari@school.sch.id,2024-2,teacher,\n" +
				"Weak,weak@school.sch.id,2024-3,student,short1\n" +
				"Letters,letters@school.sch.id,2024-4,student,onlyletters\n",
			wantCount: 4,
			wantRows: []ImportRow{
				{Line: 2, FullName: "Budi", Email: "budi@school.sch.id", IDNumber: "2024-1", Role: model.RoleStudent, Password: "kelas7a2026"},
				{Line: 3, FullName: "Sari", Email: "sari@school.sch.id", IDNumber: "2024-2", Role: model.RoleTeacher},
				{Line: 4, FullName: "Weak", Email: "weak@school.sch.id", IDNumber: "2024-3", Role: model.RoleStudent, Password: "short1",
					Problem: "Password needs at least 8 characters, with letters and digits."},
				{Line: 5, FullName: "Letters", Email: "letters@school.sch.id", IDNumber: "2024-4", Role: model.RoleStudent, Password: "onlyletters",
					Problem: "Password needs at least 8 characters, with letters and digits."},
			},
		},
		{
			name: "PRD FIELDS: User ID and name rules (WP-13)",
			csv: importHeader +
				"Budi,budi@school.sch.id,2024-1,student\n" +
				"Sari,sari@school.sch.id,NIP 1985,teacher\n" +
				"Dewi,dewi@school.sch.id," + strings.Repeat("9", 33) + ",student\n" +
				"A,a@school.sch.id,2024-4,student\n",
			wantCount: 4,
			wantProblems: []string{"",
				"User ID can have at most 32 characters: letters, digits and dashes.",
				"User ID can have at most 32 characters: letters, digits and dashes.",
				"Name must be 2 to 100 characters."},
		},
		{
			name: "emails normalized before comparing",
			csv: importHeader +
				"Budi,budi@school.sch.id,2024-1,student\n" +
				"Budi Again,budi@SCHOOL.SCH.ID,2024-2,student\n",
			wantCount:    2,
			wantProblems: []string{"", "Duplicate email in this file (first used on line 2)."},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rows, err := ParseImportCSV(c.csv)
			if err != nil {
				t.Fatalf("rejected: %v", err)
			}
			if len(rows) != c.wantCount {
				t.Fatalf("%d rows, want %d", len(rows), c.wantCount)
			}
			for i, want := range c.wantRows {
				if rows[i] != want {
					t.Errorf("row %d:\n got %+v\nwant %+v", i, rows[i], want)
				}
			}
			for i, want := range c.wantProblems {
				if rows[i].Problem != want {
					t.Errorf("line %d: problem %q, want %q", rows[i].Line, rows[i].Problem, want)
				}
			}
		})
	}
}

// A file is refused whole when no row can be read right: a missing column
// (the message names it), no data rows, more rows than the cap (refused,
// never truncated), or quoting that does not close.
func TestParseImportCSVRejects(t *testing.T) {
	cases := []struct {
		name    string
		csv     string
		mention string
	}{
		{"missing id column", "full_name,email,role\nBudi,budi@school.sch.id,student\n", "id"},
		{"empty", "", ""},
		{"only spaces", "   \n", ""},
		{"header only", importHeader, ""},
		{"one row over the cap", rowsAtCap() + "One Too Many,extra@school.sch.id,2024-x,student\n", ""},
		{"unclosed quote", importHeader + "\"Budi,budi@school.sch.id,2024-1,student\n", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseImportCSV(c.csv)
			if err == nil {
				t.Fatal("accepted")
			}
			if _, ok := IsValueError(err); !ok {
				t.Fatalf("a rejected file must be a ValueError, got %T", err)
			}
			if !strings.Contains(err.Error(), c.mention) {
				t.Fatalf("error %q does not name %q", err, c.mention)
			}
		})
	}
}

// importUsers is the users table for an import: which addresses and ID
// numbers it already holds, and what Create does. Every other
// repository call panics on the embedded nil interface, so a test that
// strays off this path says so.
type importUsers struct {
	repository.UserRepository
	takenEmails []string
	takenIDs    []string
	// late is an account somebody else adds while the import runs: Taken,
	// asked before the first row, does not see it. With lateAtInsert the
	// check before the insert misses it too, and only the unique index
	// refuses the row.
	late         *model.User
	lateAtInsert bool
	// failOn makes Create fail for one email, as a lost connection
	// halfway through an import would.
	failOn string
	// An import creates several rows at once, so the fake is locked
	// where the real repository has a database behind it.
	mu      sync.Mutex
	created []model.User
	asked   int
}

func (u *importUsers) Taken(_ context.Context, emails, ids []string) (repository.TakenUsers, error) {
	u.asked++
	out := repository.TakenUsers{Emails: map[string]bool{}, IDNumbers: map[string]bool{}}
	for _, e := range emails {
		for _, taken := range u.takenEmails {
			if e == taken {
				out.Emails[e] = true
			}
		}
	}
	for _, id := range ids {
		for _, taken := range u.takenIDs {
			if id == taken {
				out.IDNumbers[id] = true
			}
		}
	}
	return out, nil
}

func (u *importUsers) GetByEmail(_ context.Context, email string) (*model.User, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	for i := range u.created {
		if u.created[i].Email == email {
			found := u.created[i]
			return &found, nil
		}
	}
	return nil, nil
}

func (u *importUsers) Create(_ context.Context, m *model.User) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.failOn != "" && m.Email == u.failOn {
		return errors.New("connection reset")
	}
	if emailTaken, idTaken := u.heldByLate(m.Email, *m.IDNumber); emailTaken || idTaken {
		u.lateAtInsert = false // asked again, the table shows it
		return gorm.ErrDuplicatedKey
	}
	u.created = append(u.created, *m)
	return nil
}

// heldByLate reports which of email and id the late account holds.
func (u *importUsers) heldByLate(email, id string) (emailTaken, idTaken bool) {
	if u.late == nil {
		return false, false
	}
	return u.late.Email == email, strings.EqualFold(*u.late.IDNumber, id)
}

// The dry run adds what the file cannot know: the rows that would
// collide with an account that already exists. It creates nothing, and
// it asks the database once however many rows there are.
func TestImportValidateMarksRowsThatAlreadyExist(t *testing.T) {
	cases := []struct {
		name, row, want string
	}{
		{"new account", "Budi,budi@school.sch.id,2024-1,student", ""},
		{"email taken", "Taken Email,taken@school.sch.id,2024-2,student", "An account with this email already exists."},
		{"ID number taken", "Taken ID,fresh@school.sch.id,2024-9,teacher", "An account with this ID number already exists."},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo := &importUsers{takenEmails: []string{"taken@school.sch.id"}, takenIDs: []string{"2024-9"}}
			rows, err := NewUserAdminService(repo, nil, nil, nil).ImportValidate(context.Background(),
				importHeader+"Other,other@school.sch.id,2024-0,student\n"+c.row+"\n")
			if err != nil {
				t.Fatalf("validate: %v", err)
			}
			if rows[1].Problem != c.want {
				t.Fatalf("problem %q, want %q", rows[1].Problem, c.want)
			}
			if len(repo.created) != 0 || repo.asked != 1 {
				t.Fatalf("created %d, %d lookups; want none and one batch", len(repo.created), repo.asked)
			}
		})
	}
}

// An import creates the rows that pass and nothing else, each account
// active with a one-time password it must replace and the row's ID
// number. The counts add up to the rows. A row whose email or ID number is
// taken while the import runs is that row's problem, in the preview's words,
// and the rows after it are created (PRD R-6). A failure of the database
// partway keeps what was created (its passwords are in this response only),
// stops, and marks the failed row and the rows after it without leaking the
// internal error.
func TestImport(t *testing.T) {
	three := []string{
		"Budi,budi@school.sch.id,2024-A,student",
		"Sari,sari@school.sch.id,2024-B,teacher",
		"Dewi,dewi@school.sch.id,2024-C,student",
	}
	late := func(email, id string) *model.User { return &model.User{Email: email, IDNumber: &id} }
	const (
		emailTaken = "An account with this email already exists."
		idTaken    = "An account with this ID number already exists."
	)
	cases := []struct {
		name         string
		rows         []string
		taken        []string
		late         *model.User
		lateAtInsert bool
		failOn       string
		workers      int // 0 keeps the default
		wantCreated  []string
		wantProblems []string // one per row, "" where it was created
	}{
		{
			name:         "one account with its ID number",
			rows:         []string{"Budi,budi@school.sch.id,2024-1,student"},
			wantCreated:  []string{"budi@school.sch.id"},
			wantProblems: []string{""},
		},
		{
			name: "only the passing rows",
			rows: []string{
				"Budi,budi@school.sch.id,2024-1,student",
				"Sari,sari@school.sch.id,2024-2,teacher",
				"Taken Email,taken@school.sch.id,2024-3,student",
				"Wants Admin,admin@school.sch.id,2024-4,admin",
			},
			taken:       []string{"taken@school.sch.id"},
			wantCreated: []string{"budi@school.sch.id", "sari@school.sch.id"},
			wantProblems: []string{"", "", emailTaken,
				"Admin accounts cannot be created by import. Create them one at a time."},
		},
		{
			name:         "a nameless row skipped",
			rows:         []string{"Budi,budi@school.sch.id,2024-1,student", ",nameless@school.sch.id,2024-2,student"},
			wantCreated:  []string{"budi@school.sch.id"},
			wantProblems: []string{"", "Full name is required."},
		},
		{
			name:   "a failure keeps what was created and stops",
			rows:   three,
			failOn: "sari@school.sch.id",
			// One row at a time, so "the row after the failure" is
			// unambiguous: a row already in flight is created.
			workers:     1,
			wantCreated: []string{"budi@school.sch.id"},
			wantProblems: []string{"",
				"Could not be created. The import stopped at this row; the rows before it were created.",
				"Not imported: the import stopped at an earlier row."},
		},
		{
			name:         "an email taken while it runs skips that row only",
			rows:         three,
			late:         late("sari@school.sch.id", "X-1"),
			workers:      1,
			wantCreated:  []string{"budi@school.sch.id", "dewi@school.sch.id"},
			wantProblems: []string{"", emailTaken, ""},
		},
		{
			name:         "an ID number taken while it runs, in another case",
			rows:         three,
			late:         late("other@school.sch.id", "2024-b"),
			workers:      1,
			wantCreated:  []string{"budi@school.sch.id", "dewi@school.sch.id"},
			wantProblems: []string{"", idTaken, ""},
		},
		{
			name:         "both taken while it runs: the email is named, as in the preview",
			rows:         three,
			late:         late("sari@school.sch.id", "2024-B"),
			workers:      1,
			wantCreated:  []string{"budi@school.sch.id", "dewi@school.sch.id"},
			wantProblems: []string{"", emailTaken, ""},
		},
		{
			name:         "an ID number only the unique index refuses",
			rows:         three,
			late:         late("other@school.sch.id", "2024-B"),
			lateAtInsert: true,
			workers:      1,
			wantCreated:  []string{"budi@school.sch.id", "dewi@school.sch.id"},
			wantProblems: []string{"", idTaken, ""},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if c.workers > 0 {
				defer func(n int) { importWorkers = n }(importWorkers)
				importWorkers = c.workers
			}
			repo := &importUsers{takenEmails: c.taken, late: c.late, lateAtInsert: c.lateAtInsert, failOn: c.failOn}
			out, err := NewUserAdminService(repo, nil, nil, nil).Import(context.Background(), importHeader+strings.Join(c.rows, "\n")+"\n")
			if err != nil {
				t.Fatalf("a failed row must be reported, not returned: %v", err)
			}
			if out.Created != len(c.wantCreated) || out.Created+out.Skipped != len(out.Rows) || len(out.Rows) != len(c.rows) {
				t.Fatalf("created %d skipped %d of %d rows", out.Created, out.Skipped, len(out.Rows))
			}
			for i, r := range out.Rows {
				if r.Problem != c.wantProblems[i] {
					t.Errorf("line %d: problem %q, want %q", r.Line, r.Problem, c.wantProblems[i])
				}
			}
			var created, passwords []string
			for _, u := range repo.created {
				created = append(created, u.Email)
				if u.Status != model.StatusActive || !u.MustChangePassword || u.HashedPassword == "" || u.ID == uuid.Nil || u.IDNumber == nil || *u.IDNumber == "" {
					t.Errorf("%s: %+v", u.Email, u)
				}
			}
			for _, p := range out.Passwords {
				if p.TemporaryPassword == "" {
					t.Errorf("%s: empty one-time password", p.Email)
				}
				passwords = append(passwords, p.Email)
			}
			sort.Strings(created)
			sort.Strings(passwords)
			if strings.Join(created, ",") != strings.Join(c.wantCreated, ",") || strings.Join(passwords, ",") != strings.Join(c.wantCreated, ",") {
				t.Fatalf("created %v, passwords for %v; want %v", created, passwords, c.wantCreated)
			}
		})
	}
}

func (u *importUsers) AccountTaken(_ context.Context, email, id string, _ uuid.UUID) (bool, bool, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	emailTaken, idTaken := slices.Contains(u.takenEmails, email), id != "" && slices.Contains(u.takenIDs, id)
	for i := range u.created {
		emailTaken = emailTaken || u.created[i].Email == email
		idTaken = idTaken || (id != "" && u.created[i].IDNumber != nil && strings.EqualFold(*u.created[i].IDNumber, id))
	}
	if !u.lateAtInsert {
		lateEmail, lateID := u.heldByLate(email, id)
		emailTaken, idTaken = emailTaken || lateEmail, idTaken || lateID
	}
	return emailTaken, idTaken, nil
}
