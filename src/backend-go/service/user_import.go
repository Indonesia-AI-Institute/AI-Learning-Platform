package service

import (
	"context"
	"encoding/csv"
	"errors"
	"io"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"unicode/utf8"

	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/events"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Bulk user import. The CSV arrives as a string (the browser reads the
// file with File.text() and posts it in the JSON body), so parsing and
// validating it is a pure function over that text: ParseImportCSV knows
// nothing about the database or HTTP and is tested on its own.
//
// Two routes use it. The dry run (ImportValidate) adds the problems the
// file cannot see — a row whose email or ID number already belongs to an
// account — and creates nothing; Import creates the rows that pass.

// ImportMaxRows is the most data rows one import may carry. It is
// enforced here and not only in the browser: every row costs a password
// hash (bcrypt at cost 12, which parity with passlib fixes, about a
// third of a second), so an unbounded file would hold a request open for
// hours. A file over the cap is rejected whole rather than truncated, so
// nobody can send 600 rows and believe all of them arrived.
const ImportMaxRows = 500

// importColumns are the required headers, in the order the message about
// a missing one lists them. An optional "password" column may follow
// (D-021): a row with a password keeps it, a row without one gets a
// generated password.
var importColumns = []string{"full_name", "email", "id", "role"}

// ImportRow is one parsed CSV row and the verdict on it.
type ImportRow struct {
	Line     int // 1-based line number in the file, for the UI
	FullName string
	Email    string
	IDNumber string
	Role     model.UserRole
	// Password is the row's own password from the optional column, ""
	// for a generated one. It is never sent back in the preview.
	Password string
	Problem  string // "" when the row is importable
}

// ParseImportCSV reads an import file and reports, row by row, what can
// be created. It fails whole only when no row could be read correctly:
// no data, a missing column, more rows than the cap, or quoting the CSV
// parser cannot make sense of. Everything else is one row's problem and
// leaves the other rows importable.
func ParseImportCSV(text string) ([]ImportRow, error) {
	// Excel on Windows writes a UTF-8 BOM, which would make the first
	// header literally "\ufefffull_name" and fail the column check over
	// a column the admin can plainly see in their file.
	text = strings.TrimPrefix(text, "\ufeff")
	if strings.TrimSpace(text) == "" {
		return nil, valueErr("The CSV file is empty.")
	}

	r := csv.NewReader(strings.NewReader(text))
	// A row may be short or carry extra columns: a missing cell is that
	// row's problem, reported below, not a reason to reject the file.
	// CRLF endings are handled by encoding/csv itself.
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true

	header, err := r.Read()
	if err != nil {
		return nil, valueErr(csvProblem(err))
	}
	col, missing := importHeaderIndex(header)
	if len(missing) > 0 {
		return nil, valueErr("The CSV must have the columns " + strings.Join(importColumns, ", ") +
			". Missing: " + strings.Join(missing, ", ") + ".")
	}

	rows := make([]ImportRow, 0, 64)
	// Where an email or ID number was first used, to name that line in
	// the duplicate's problem.
	firstEmail, firstID := map[string]int{}, map[string]int{}
	for {
		rec, err := r.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, valueErr(csvProblem(err))
		}
		// The newline at the end of the file, and the ",,," row some
		// spreadsheets write after it, are not rows.
		if blankRecord(rec) {
			continue
		}
		if len(rows) == ImportMaxRows {
			return nil, valueErr("A single import is limited to " + strconv.Itoa(ImportMaxRows) +
				" rows. Split the file and import it in parts.")
		}
		line, _ := r.FieldPos(0)
		row := parseImportRow(line, rec, col)
		if row.Problem == "" {
			if first, dup := firstEmail[row.Email]; dup {
				row.Problem = "Duplicate email in this file (first used on line " + strconv.Itoa(first) + ")."
			} else if first, dup := firstID[strings.ToLower(row.IDNumber)]; dup {
				row.Problem = "Duplicate ID number in this file (first used on line " + strconv.Itoa(first) + ")."
			}
		}
		// Only an importable row claims its email and ID number: a row
		// that is not going to be created must not make a later, good
		// row look like a duplicate of it.
		if row.Problem == "" {
			firstEmail[row.Email], firstID[strings.ToLower(row.IDNumber)] = row.Line, row.Line
		}
		rows = append(rows, row)
	}
	if len(rows) == 0 {
		return nil, valueErr("The CSV has no data rows.")
	}
	return rows, nil
}

// parseImportRow reads one record and names the first thing wrong with
// it. The messages are read by an admin fixing a spreadsheet, so each
// one says what to change.
func parseImportRow(line int, rec []string, col map[string]int) ImportRow {
	row := ImportRow{
		Line:     line,
		FullName: importField(rec, col, "full_name"),
		IDNumber: importField(rec, col, "id"),
	}
	row.Email = importField(rec, col, "email")
	roleText := importField(rec, col, "role")
	// Not trimmed: spaces may be part of a password.
	if i, ok := col["password"]; ok && i < len(rec) {
		row.Password = rec[i]
	}

	// Normalizing the address does what the registration route does to
	// it, so the same two rows that would collide on the users table's
	// unique index collide here.
	email, reason := utils.NormalizeEmail(row.Email)
	if reason == "" {
		row.Email = email
	}
	// Only "teacher" and "student": bulk creation of admins is not
	// offered, so a typo in this column can never hand out the admin
	// screens.
	switch strings.ToLower(roleText) {
	case "student":
		row.Role = model.RoleStudent
	case "teacher":
		row.Role = model.RoleTeacher
	}

	switch {
	case row.FullName == "":
		row.Problem = "Full name is required."
	case !utils.FullNameFits(row.FullName):
		row.Problem = utils.FullNameRuleMessage
	case row.Email == "":
		row.Problem = "Email is required."
	case reason != "":
		row.Problem = reason
	case roleText == "":
		row.Problem = "Role is required: use teacher or student."
	case strings.EqualFold(roleText, "admin"):
		row.Problem = "Admin accounts cannot be created by import. Create them one at a time."
	case row.Role == "":
		row.Problem = `Role must be teacher or student, not "` + shortly(roleText) + `".`
	case row.IDNumber == "":
		row.Problem = "ID number is required."
	case !utils.UserIDFits(row.IDNumber):
		row.Problem = utils.UserIDRuleMessage
	case row.Password != "" && !utils.PasswordFits(row.Password):
		row.Problem = utils.PasswordRuleMessage
	}
	return row
}

// importHeaderIndex maps each required column to its position. Capitals
// and surrounding spaces in a hand-edited header say nothing about the
// data, so they are not a reason to reject the file; extra columns are
// ignored.
func importHeaderIndex(header []string) (map[string]int, []string) {
	col := make(map[string]int, len(header))
	for i, name := range header {
		key := strings.ToLower(strings.TrimSpace(name))
		if _, dup := col[key]; !dup {
			col[key] = i
		}
	}
	var missing []string
	for _, want := range importColumns {
		if _, ok := col[want]; !ok {
			missing = append(missing, want)
		}
	}
	return col, missing
}

func importField(rec []string, col map[string]int, name string) string {
	i, ok := col[name]
	if !ok || i >= len(rec) {
		return ""
	}
	return strings.TrimSpace(rec[i])
}

func blankRecord(rec []string) bool {
	for _, f := range rec {
		if strings.TrimSpace(f) != "" {
			return false
		}
	}
	return true
}

// csvProblem explains a file encoding/csv could not read. Its own
// message names the line and what is wrong with it ("bare \" in
// non-quoted-field"); that is about the admin's own file, so it is shown
// to them.
func csvProblem(err error) string {
	var pe *csv.ParseError
	if errors.As(err, &pe) {
		return "The CSV could not be read: " + pe.Error() + "."
	}
	return "The CSV could not be read."
}

// shortly caps a value quoted back into a problem message, so one very
// long cell cannot turn the preview into a wall of text.
func shortly(s string) string {
	const max = 32
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	return string([]rune(s)[:max]) + "…"
}

// ImportValidate is the dry run behind the wizard's preview step: it
// parses the file and adds the problems the file itself cannot see — a
// row whose email or ID number already belongs to an account. It creates
// nothing.
func (s *UserAdminService) ImportValidate(ctx context.Context, text string) ([]ImportRow, error) {
	rows, err := ParseImportCSV(text)
	if err != nil {
		return nil, err
	}
	if err := s.markTaken(ctx, rows); err != nil {
		return nil, err
	}
	return rows, nil
}

// markTaken marks the rows that would collide with an account that
// already exists. The whole file is checked in one call, so the number of
// queries does not grow with the number of rows.
func (s *UserAdminService) markTaken(ctx context.Context, rows []ImportRow) error {
	emails := make([]string, 0, len(rows))
	ids := make([]string, 0, len(rows))
	for _, r := range rows {
		if r.Problem != "" {
			continue
		}
		emails = append(emails, r.Email)
		ids = append(ids, r.IDNumber)
	}
	if len(emails) == 0 {
		return nil
	}
	taken, err := s.users.Taken(ctx, emails, ids)
	if err != nil {
		return err
	}
	for i := range rows {
		switch {
		case rows[i].Problem != "":
		case taken.Emails[rows[i].Email]:
			rows[i].Problem = importEmailTaken
		case taken.IDNumbers[strings.ToLower(rows[i].IDNumber)]:
			rows[i].Problem = importIDTaken
		}
	}
	return nil
}

// ImportPassword is one new account's password, handed to the admin in
// the import response. It is generated per account, stored only as a
// hash, and never served again: the browser builds its download from
// this one response.
type ImportPassword struct {
	Email             string
	TemporaryPassword string
}

// ImportOutcome is what an import actually did. Created counts the rows
// whose accounts exist now, Skipped every other row, and each skipped
// row carries the reason in its Problem — so Created + Skipped is always
// the number of rows, and a partly finished import cannot be reported as
// a complete one.
type ImportOutcome struct {
	Rows      []ImportRow
	Created   int
	Skipped   int
	Passwords []ImportPassword
}

// Problems for a row the file was happy with but the database was not. The
// preview and the import say a taken email or ID number in the same words.
const (
	importEmailTaken = "An account with this email already exists."
	importIDTaken    = "An account with this ID number already exists."
	importFailed     = "Could not be created. The import stopped at this row; the rows before it were created."
	importStopped    = "Not imported: the import stopped at an earlier row."
)

// importWorkers is how many rows are created at once. Hashing one
// password costs about a third of a second (bcrypt at cost 12), so a
// full file in series would take minutes. Hashing is pure CPU, so this
// is bounded by the cores and deliberately leaves half of them to
// everyone else's requests. Tests set it to 1 where the order of the
// rows has to be exact.
var importWorkers = max(1, min(runtime.GOMAXPROCS(0)/2, 4))

// Import creates an account for every row that passes the same checks
// the dry run reports, and returns each new account's one-time password.
//
// Each row is its own insert and nothing is rolled back: the passwords
// exist only in this response, so undoing the rows that succeeded would
// leave the admin with accounts whose passwords nobody has. An error
// that is not the row's fault (a lost connection, say) therefore stops
// the import rather than rolling it back, and every row says what became
// of it.
func (s *UserAdminService) Import(ctx context.Context, text string) (*ImportOutcome, error) {
	rows, err := s.ImportValidate(ctx, text)
	if err != nil {
		return nil, err
	}

	// Index-aligned with rows, so the response is in the file's order
	// however the work was shared out.
	passwords := make([]string, len(rows))
	var stopped atomic.Bool
	todo := make(chan int)
	var wg sync.WaitGroup
	for w := 0; w < importWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range todo {
				if stopped.Load() {
					rows[i].Problem = importStopped
					continue
				}
				// The same path as creating an account one-by-one, so an
				// imported account behaves identically: active, with a
				// generated password it must replace at first sign-in.
				id := rows[i].IDNumber
				_, password, err := s.create(ctx, RegisterInput{FullName: rows[i].FullName,
					Email: rows[i].Email, Role: rows[i].Role, IDNumber: &id, Password: rows[i].Password}, events.SourceCSV)
				taken, isTaken := IsFieldErrors(err)
				switch {
				case err == nil:
					passwords[i] = password
				case isTaken:
					// Somebody else took the row's email or ID number while
					// the import ran. That is about this row only, so the
					// rest of the file is unaffected.
					rows[i].Problem = importTakenProblem(taken)
				default:
					// Something is wrong with the database rather than
					// with this row, so the remaining rows are not thrown
					// at it. The error is recorded for the operator; the
					// client is told only that the import stopped here.
					log.Error().Err(err).Int("line", rows[i].Line).Msg("user_import.row_failed")
					rows[i].Problem = importFailed
					stopped.Store(true)
				}
			}
		}()
	}
	for i := range rows {
		if rows[i].Problem == "" {
			todo <- i
		}
	}
	close(todo)
	wg.Wait()

	// Counted from the rows themselves, so the counts, the rows and the
	// passwords cannot disagree: a row with no problem was created and
	// has exactly one password.
	out := &ImportOutcome{Rows: rows, Passwords: make([]ImportPassword, 0, len(rows))}
	for i := range rows {
		if rows[i].Problem != "" {
			out.Skipped++
			continue
		}
		out.Created++
		out.Passwords = append(out.Passwords, ImportPassword{Email: rows[i].Email, TemporaryPassword: passwords[i]})
	}
	return out, nil
}

// importTakenProblem says which value of a row another account has: the
// email when both are taken, as markTaken does.
func importTakenProblem(taken FieldErrors) string {
	if taken[0].Field == "email" {
		return importEmailTaken
	}
	return importIDTaken
}
