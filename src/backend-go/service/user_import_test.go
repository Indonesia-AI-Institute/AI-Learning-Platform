package service

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// The header every fixture starts with. Line 1 is the header, so the
// first data row is line 2: the numbers an admin reads in the preview
// are the ones their spreadsheet shows.
const importHeader = "full_name,email,id,role\n"

// The four columns, the two roles, and a quoted field holding a comma —
// the reason this uses encoding/csv rather than strings.Split.
func TestImportParsesTheColumnsAndBothRoles(t *testing.T) {
	rows, err := ParseImportCSV(importHeader +
		"Budi Santoso,budi@school.sch.id,2024-1,student\n" +
		"\"Sari, S.Pd.\",sari@school.sch.id,T-7,TEACHER\n")
	if err != nil {
		t.Fatalf("a good file was rejected: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("want 2 rows, got %d: %+v", len(rows), rows)
	}
	want := []ImportRow{
		{Line: 2, FullName: "Budi Santoso", Email: "budi@school.sch.id", IDNumber: "2024-1", Role: model.RoleStudent},
		{Line: 3, FullName: "Sari, S.Pd.", Email: "sari@school.sch.id", IDNumber: "T-7", Role: model.RoleTeacher},
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d:\n got %+v\nwant %+v", i, rows[i], want[i])
		}
	}
}

// Excel on Windows writes a UTF-8 BOM, which makes the first header
// literally "\ufefffull_name" and would fail the column check with a
// message naming a column the admin can plainly see in their file. It is
// the single most likely way a real import fails, so it is stripped.
func TestImportStripsAUTF8BOM(t *testing.T) {
	rows, err := ParseImportCSV("\ufeff" + importHeader + "Budi,budi@school.sch.id,2024-1,student\n")
	if err != nil {
		t.Fatalf("a file with a BOM was rejected: %v", err)
	}
	if len(rows) != 1 || rows[0].Problem != "" {
		t.Fatalf("want one importable row, got %+v", rows)
	}
}

// The same file saved on Windows: CRLF line endings must not become part
// of the last column's value, which would make every role unknown.
func TestImportHandlesCRLFLineEndings(t *testing.T) {
	rows, err := ParseImportCSV("full_name,email,id,role\r\nBudi,budi@school.sch.id,2024-1,student\r\n")
	if err != nil {
		t.Fatalf("a CRLF file was rejected: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("want one row, got %+v", rows)
	}
	if rows[0].Role != model.RoleStudent || rows[0].Problem != "" {
		t.Errorf("CRLF leaked into the row: %+v", rows[0])
	}
}

// A hand-edited header carries capitals and stray spaces; neither says
// anything about the data, so neither is a reason to reject the file.
func TestImportHeaderIsCaseAndSpaceInsensitive(t *testing.T) {
	rows, err := ParseImportCSV(" Full_Name , EMAIL ,Id, Role \nBudi,budi@school.sch.id,2024-1,student\n")
	if err != nil {
		t.Fatalf("a header with capitals and spaces was rejected: %v", err)
	}
	if len(rows) != 1 || rows[0].Problem != "" {
		t.Fatalf("want one importable row, got %+v", rows)
	}
}

// A trailing newline at the end of the file, and the ",,," row some
// spreadsheets write, are not rows: they would otherwise show up in the
// preview as blank rows the admin never typed.
func TestImportIgnoresBlankTrailingRows(t *testing.T) {
	rows, err := ParseImportCSV(importHeader + "Budi,budi@school.sch.id,2024-1,student\n,,,\n\n")
	if err != nil {
		t.Fatalf("a file with blank trailing rows was rejected: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("want one row, got %d: %+v", len(rows), rows)
	}
}

// A misnamed or missing column makes every row wrong, so the file is
// rejected whole rather than reported as 500 broken rows. The message
// names what is missing, since that is what the admin has to fix.
func TestImportRejectsAMissingColumn(t *testing.T) {
	_, err := ParseImportCSV("full_name,email,role\nBudi,budi@school.sch.id,student\n")
	if err == nil {
		t.Fatal("a file with no id column was accepted")
	}
	if !strings.Contains(err.Error(), "id") {
		t.Errorf("the error must name the missing column, got %q", err)
	}
	if _, ok := IsValueError(err); !ok {
		t.Errorf("a rejected file must be a ValueError, got %T", err)
	}
}

// An empty upload, and a file that is only a header, are both told apart
// from a file of broken rows: there is nothing to preview.
func TestImportRejectsAFileWithNoRows(t *testing.T) {
	for name, csv := range map[string]string{"empty": "", "spaces": "   \n", "header only": importHeader} {
		if _, err := ParseImportCSV(csv); err == nil {
			t.Errorf("%s: a file with no data rows was accepted", name)
		}
	}
}

// The cap is enforced here, not only in the browser: a hand-posted file
// of 10,000 rows would otherwise hold a request open for an hour.
// The whole file is rejected rather than truncated, so nobody can believe
// they imported 600 users and got 500.
func TestImportRejectsMoreThanTheRowCap(t *testing.T) {
	var b strings.Builder
	b.WriteString(importHeader)
	for i := 0; i < ImportMaxRows; i++ {
		fmt.Fprintf(&b, "Student %d,s%d@school.sch.id,2024-%d,student\n", i, i, i)
	}
	atCap := b.String()
	rows, err := ParseImportCSV(atCap)
	if err != nil {
		t.Fatalf("a file of exactly %d rows was rejected: %v", ImportMaxRows, err)
	}
	if len(rows) != ImportMaxRows {
		t.Fatalf("want %d rows, got %d", ImportMaxRows, len(rows))
	}

	over := atCap + "One Too Many,extra@school.sch.id,2024-x,student\n"
	if _, err := ParseImportCSV(over); err == nil {
		t.Fatalf("a file of %d rows was accepted", ImportMaxRows+1)
	}
}

// Quoting that does not close is a broken file, not a broken row: the
// parser cannot tell where the remaining rows begin. The message carries
// encoding/csv's own, which names the line.
func TestImportRejectsMalformedQuoting(t *testing.T) {
	_, err := ParseImportCSV(importHeader + "\"Budi,budi@school.sch.id,2024-1,student\n")
	if err == nil {
		t.Fatal("a file with an unclosed quote was accepted")
	}
}

// One bad row is that row's problem and nobody else's: the rest of the
// file still imports. Every message is read by an admin fixing a
// spreadsheet, so it says what to change.
func TestImportMarksBadRowsWithoutFailingTheFile(t *testing.T) {
	rows, err := ParseImportCSV(importHeader +
		"Budi,budi@school.sch.id,2024-1,student\n" + // fine
		",blank@school.sch.id,2024-2,student\n" + // no name
		"No Email,,2024-3,student\n" + // no email
		"Bad Email,not-an-email,2024-4,student\n" + // unusable email
		"Wants Admin,admin@school.sch.id,2024-5,admin\n" + // admin by import
		"Odd Role,odd@school.sch.id,2024-6,guru\n" + // unknown role
		"No Role,norole@school.sch.id,2024-7,\n" + // blank role
		"No ID,noid@school.sch.id,,student\n") // no id
	if err != nil {
		t.Fatalf("rows with problems must not fail the file: %v", err)
	}
	if len(rows) != 8 {
		t.Fatalf("want 8 rows, got %d: %+v", len(rows), rows)
	}
	if rows[0].Problem != "" {
		t.Errorf("line 2 is importable, got problem %q", rows[0].Problem)
	}
	want := map[int]string{
		3: "Full name is required.",
		4: "Email is required.",
		5: "An email address must have an @-sign.",
		6: "Admin accounts cannot be created by import. Create them one at a time.",
		7: `Role must be teacher or student, not "guru".`,
		8: "Role is required: use teacher or student.",
		9: "ID number is required.",
	}
	for _, r := range rows[1:] {
		if r.Problem != want[r.Line] {
			t.Errorf("line %d: problem %q, want %q", r.Line, r.Problem, want[r.Line])
		}
	}
}

// Two rows asking for the same account is a mistake inside the file,
// caught before anything is created. The first use stands and the later
// one is marked, naming the line it collides with so the admin can go
// and look at it.
func TestImportMarksDuplicatesWithinTheFile(t *testing.T) {
	rows, err := ParseImportCSV(importHeader +
		"Budi,budi@school.sch.id,2024-1,student\n" +
		"Budi Again,budi@school.sch.id,2024-2,student\n" +
		"Sari,sari@school.sch.id,2024-1,teacher\n")
	if err != nil {
		t.Fatalf("duplicates must not fail the file: %v", err)
	}
	if rows[0].Problem != "" {
		t.Errorf("the first use of an email must stand, got %q", rows[0].Problem)
	}
	if want := "Duplicate email in this file (first used on line 2)."; rows[1].Problem != want {
		t.Errorf("line 3: problem %q, want %q", rows[1].Problem, want)
	}
	if want := "Duplicate ID number in this file (first used on line 2)."; rows[2].Problem != want {
		t.Errorf("line 4: problem %q, want %q", rows[2].Problem, want)
	}
}

// Addresses differing only in the domain's case are the same mailbox and
// would collide on the users table's unique index, so they are one
// duplicate here rather than one failed insert later.
func TestImportNormalizesEmailsBeforeComparingThem(t *testing.T) {
	rows, err := ParseImportCSV(importHeader +
		"Budi,budi@school.sch.id,2024-1,student\n" +
		"Budi Again,budi@SCHOOL.SCH.ID,2024-2,student\n")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if rows[0].Email != "budi@school.sch.id" {
		t.Errorf("email not normalized: %q", rows[0].Email)
	}
	if !strings.HasPrefix(rows[1].Problem, "Duplicate email") {
		t.Errorf("line 3: problem %q, want a duplicate email", rows[1].Problem)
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
	// failOn makes Create fail for one email, as a lost connection
	// halfway through an import would.
	failOn  string
	failErr error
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
		return u.failErr
	}
	u.created = append(u.created, *m)
	return nil
}

// The dry run adds what the file cannot know: the rows that would
// collide with an account that already exists. It creates nothing, and
// it asks the database once however many rows there are.
func TestImportValidateMarksRowsThatAlreadyExist(t *testing.T) {
	repo := &importUsers{takenEmails: []string{"taken@school.sch.id"}, takenIDs: []string{"2024-9"}}
	svc := NewUserAdminService(repo, nil, nil, nil)

	rows, err := svc.ImportValidate(context.Background(), importHeader+
		"Budi,budi@school.sch.id,2024-1,student\n"+
		"Taken Email,taken@school.sch.id,2024-2,student\n"+
		"Taken ID,fresh@school.sch.id,2024-9,teacher\n")
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if rows[0].Problem != "" {
		t.Errorf("line 2 is importable, got %q", rows[0].Problem)
	}
	if want := "An account with this email already exists."; rows[1].Problem != want {
		t.Errorf("line 3: problem %q, want %q", rows[1].Problem, want)
	}
	if want := "An account with this ID number already exists."; rows[2].Problem != want {
		t.Errorf("line 4: problem %q, want %q", rows[2].Problem, want)
	}
	if len(repo.created) != 0 {
		t.Errorf("a dry run created %d accounts", len(repo.created))
	}
	if repo.asked != 1 {
		t.Errorf("the existing accounts must be looked up in one batch, got %d lookups", repo.asked)
	}
}

// An import creates the rows that pass and nothing else, and hands back
// each new account's one-time password. The password is in the response
// only: nothing re-serves it, so the counts and the list must agree.
func TestImportCreatesOnlyThePassingRows(t *testing.T) {
	repo := &importUsers{takenEmails: []string{"taken@school.sch.id"}}
	svc := NewUserAdminService(repo, nil, nil, nil)

	out, err := svc.Import(context.Background(), importHeader+
		"Budi,budi@school.sch.id,2024-1,student\n"+
		"Sari,sari@school.sch.id,2024-2,teacher\n"+
		"Taken Email,taken@school.sch.id,2024-3,student\n"+
		"Wants Admin,admin@school.sch.id,2024-4,admin\n")
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if out.Created != 2 || out.Skipped != 2 {
		t.Errorf("created %d skipped %d, want 2 and 2", out.Created, out.Skipped)
	}
	if len(out.Passwords) != out.Created {
		t.Errorf("%d passwords for %d created accounts", len(out.Passwords), out.Created)
	}
	// Every account created must behave like one an admin created
	// one-by-one: active, and forced to replace the password.
	for i := range repo.created {
		u := repo.created[i]
		if u.Status != model.StatusActive || !u.MustChangePassword {
			t.Errorf("%s: status %q must_change_password %v", u.Email, u.Status, u.MustChangePassword)
		}
		if u.HashedPassword == "" {
			t.Errorf("%s: no password hash stored", u.Email)
		}
	}
	for _, p := range out.Passwords {
		if p.TemporaryPassword == "" {
			t.Errorf("%s: empty one-time password", p.Email)
		}
	}
}

// What the counts and the rows say must add up, in every case: a row is
// either created or skipped with a reason, so "created: 500" can never
// be reported for a file where 201 rows never made it.
func TestImportCountsAccountForEveryRow(t *testing.T) {
	repo := &importUsers{}
	svc := NewUserAdminService(repo, nil, nil, nil)

	out, err := svc.Import(context.Background(), importHeader+
		"Budi,budi@school.sch.id,2024-1,student\n"+
		",nameless@school.sch.id,2024-2,student\n")
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if out.Created+out.Skipped != len(out.Rows) {
		t.Errorf("created %d + skipped %d != %d rows", out.Created, out.Skipped, len(out.Rows))
	}
	ok := 0
	for _, r := range out.Rows {
		if r.Problem == "" {
			ok++
		}
	}
	if ok != out.Created {
		t.Errorf("%d rows report no problem but %d were created", ok, out.Created)
	}
}

// A failure partway through does not undo the accounts already created:
// their one-time passwords are in this response and nowhere else, so
// throwing them away would leave accounts nobody can sign in to. The
// import stops at the failure instead of hammering a broken database,
// and says so row by row — the rows before it are reported as created,
// the failed row and the rows after it as not imported.
func TestImportKeepsWhatItCreatedWhenARowFails(t *testing.T) {
	// One row at a time, so "the row after the failure" is unambiguous:
	// rows are normally created a few at a time, and one already in
	// flight when the failure happens is created and reported as created.
	defer func(n int) { importWorkers = n }(importWorkers)
	importWorkers = 1

	repo := &importUsers{failOn: "sari@school.sch.id", failErr: errors.New("connection reset")}
	svc := NewUserAdminService(repo, nil, nil, nil)

	out, err := svc.Import(context.Background(), importHeader+
		"Budi,budi@school.sch.id,2024-1,student\n"+
		"Sari,sari@school.sch.id,2024-2,teacher\n"+
		"Dewi,dewi@school.sch.id,2024-3,student\n")
	if err != nil {
		t.Fatalf("a failed row must be reported, not returned as an error: %v", err)
	}
	if out.Created != 1 || out.Skipped != 2 {
		t.Fatalf("created %d skipped %d, want 1 and 2", out.Created, out.Skipped)
	}
	if len(repo.created) != 1 || repo.created[0].Email != "budi@school.sch.id" {
		t.Errorf("the row before the failure must stand: %+v", repo.created)
	}
	if out.Rows[0].Problem != "" {
		t.Errorf("line 2 was created, got problem %q", out.Rows[0].Problem)
	}
	if out.Rows[1].Problem == "" {
		t.Error("the failed row must carry a problem")
	}
	// The error's own text is not shown to the client; the row still
	// has to say that it was not imported.
	if strings.Contains(out.Rows[1].Problem, "connection reset") {
		t.Errorf("the internal error leaked to the client: %q", out.Rows[1].Problem)
	}
	if out.Rows[2].Problem == "" {
		t.Error("a row after the failure must say it was not imported")
	}
	// Nothing was created for the rows that failed, so there must be no
	// password claiming otherwise.
	if len(out.Passwords) != 1 {
		t.Errorf("%d passwords for 1 created account", len(out.Passwords))
	}
	if len(out.Passwords) == 1 && out.Passwords[0].Email != "budi@school.sch.id" {
		t.Errorf("password returned for the wrong account: %q", out.Passwords[0].Email)
	}
}

// The admin's own ID numbers are theirs; an import must not quietly turn
// a blank one into something. uuid is imported for the fake's sake, so
// this also pins that a created account carries the row's ID number.
func TestImportStoresTheRowsIDNumber(t *testing.T) {
	repo := &importUsers{}
	svc := NewUserAdminService(repo, nil, nil, nil)

	if _, err := svc.Import(context.Background(), importHeader+
		"Budi,budi@school.sch.id,2024-1,student\n"); err != nil {
		t.Fatalf("import: %v", err)
	}
	if len(repo.created) != 1 {
		t.Fatalf("want one account, got %d", len(repo.created))
	}
	u := repo.created[0]
	if u.IDNumber == nil || *u.IDNumber != "2024-1" {
		t.Errorf("id number %v, want 2024-1", u.IDNumber)
	}
	if u.ID == uuid.Nil {
		t.Error("an imported account must get an id")
	}
}
