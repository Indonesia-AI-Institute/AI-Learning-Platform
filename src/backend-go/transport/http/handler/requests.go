package handler

import (
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Request bodies, validated field by field in the order the retired Python
// API's pydantic schemas declared them, with the same limits and messages
// (the web app reads that shape; Rule 5).

var (
	required    = utils.Field{}
	optional    = utils.Field{Optional: true}
	optionalNil = utils.Field{Optional: true, Nullable: true}
	body        = []any{"body"}
)

// idNumberRule is the school-issued teacher/student/admin ID a
// registration carries for the approving admin to check.
// PRD FIELDS (WP-13): at most 32 letters, digits and dashes.
var idNumberRule = utils.StrRule{Field: required, MaxLen: 64, After: userIDShape}

// fullNameRule is a person's name: 2 to 100 characters after trimming
// (PRD FIELDS, WP-13). The 255 cap only bounds what is read.
var fullNameRule = utils.StrRule{Field: required, MaxLen: 255, After: fullNameShape}

// newPasswordRule is a password a person chooses (registration, first
// admin, change): the PRD's rule, letters and digits included (WP-13).
var newPasswordRule = utils.StrRule{Field: required, MaxLen: passwordMaxLen, After: passwordShape}

func userIDShape(v string) (string, error) {
	v = strings.TrimFunc(v, isPySpace)
	if v == "" {
		return "", valueMsg("ID number is required.")
	}
	if !utils.UserIDFits(v) {
		return "", valueMsg(utils.UserIDRuleMessage)
	}
	return v, nil
}

func fullNameShape(v string) (string, error) {
	v = strings.TrimFunc(v, isPySpace)
	if v == "" {
		return "", valueMsg("Full name is required.")
	}
	if !utils.FullNameFits(v) {
		return "", valueMsg(utils.FullNameRuleMessage)
	}
	return v, nil
}

// passwordMaxLen bounds what is hashed; bcrypt-sha256 accepts any length,
// so this only caps the work a single request can cause.
const passwordMaxLen = 128

func parseRegister(errs *utils.Errors, raw any) service.RegisterInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.RegisterInput{}
	}
	name, _ := errs.Str(obj, body, "full_name", fullNameRule)
	email, _ := errs.Email(obj, body, "email", required)
	password, _ := errs.Str(obj, body, "password", newPasswordRule)
	// Admins are never self-registered: the first one comes from first-run
	// setup, the rest are created by an admin.
	role, _ := errs.Enum(obj, body, "role", required, "student", "teacher")
	idNumber, _ := errs.Str(obj, body, "id_number", idNumberRule)
	if errs.Len() > 0 {
		return service.RegisterInput{}
	}
	return service.RegisterInput{FullName: *name, Email: *email, Password: *password, Role: model.RoleFromAPI(*role),
		IDNumber: idNumber}
}

func parseChangePassword(errs *utils.Errors, raw any) (current, next string) {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return "", ""
	}
	c, _ := errs.Str(obj, body, "current_password", utils.StrRule{Field: required, MinLen: 1, MaxLen: passwordMaxLen})
	n, _ := errs.Str(obj, body, "new_password", newPasswordRule)
	if errs.Len() > 0 {
		return "", ""
	}
	return *c, *n
}

func parseSetupCode(errs *utils.Errors, obj map[string]any) string {
	code, _ := errs.Str(obj, body, "setup_code", utils.StrRule{Field: required, MinLen: 1, MaxLen: 64})
	if code == nil {
		return ""
	}
	return *code
}

func parseSetupVerify(errs *utils.Errors, raw any) string {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return ""
	}
	return parseSetupCode(errs, obj)
}

func parseSetupAdmin(errs *utils.Errors, raw any) (string, service.RegisterInput) {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return "", service.RegisterInput{}
	}
	code := parseSetupCode(errs, obj)
	name, _ := errs.Str(obj, body, "full_name", fullNameRule)
	email, _ := errs.Email(obj, body, "email", required)
	idNumber, _ := errs.Str(obj, body, "id_number", idNumberRule)
	password, _ := errs.Str(obj, body, "password", newPasswordRule)
	if errs.Len() > 0 {
		return "", service.RegisterInput{}
	}
	return code, service.RegisterInput{FullName: *name, Email: *email, Password: *password, Role: model.RoleAdmin,
		IDNumber: idNumber}
}

// parseAdminCreateUser reads an admin's new account. There is no password:
// the server generates a temporary one.
func parseAdminCreateUser(errs *utils.Errors, raw any) service.RegisterInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.RegisterInput{}
	}
	name, _ := errs.Str(obj, body, "full_name", fullNameRule)
	email, _ := errs.Email(obj, body, "email", required)
	role, _ := errs.Enum(obj, body, "role", required, "student", "teacher", "admin")
	// PRD FIELDS: the User ID is required for new accounts (D-022 Q-3;
	// older accounts without one are left as they are).
	idNumber, _ := errs.Str(obj, body, "id_number", idNumberRule)
	// AS-1, D-021: Generate is the default; a typed password must meet the
	// PRD's rule. Either way the user must change it at first sign-in.
	password, _ := errs.Str(obj, body, "password", utils.StrRule{Field: optionalNil, MaxLen: passwordMaxLen,
		After: passwordShape})
	if errs.Len() > 0 {
		return service.RegisterInput{}
	}
	in := service.RegisterInput{FullName: *name, Email: *email, Role: model.RoleFromAPI(*role), IDNumber: idNumber}
	if password != nil {
		in.Password = *password
	}
	return in
}

// parseAdminEditUser reads an account edit (A-3, D-043 Q-b): the same
// field rules as creating one.
func parseAdminEditUser(errs *utils.Errors, raw any) service.EditInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.EditInput{}
	}
	name, _ := errs.Str(obj, body, "full_name", fullNameRule)
	email, _ := errs.Email(obj, body, "email", required)
	idNumber, _ := errs.Str(obj, body, "id_number", idNumberRule)
	if errs.Len() > 0 {
		return service.EditInput{}
	}
	return service.EditInput{FullName: *name, Email: *email, IDNumber: *idNumber}
}

// passwordShape checks a password an admin chose against the PRD's rule.
func passwordShape(v string) (string, error) {
	if !utils.PasswordFits(v) {
		return "", valueMsg(utils.PasswordRuleMessage)
	}
	return v, nil
}

// parseAdminApprove reads an approval's optional role (PRD R-7, AS-2): the
// admin may confirm or change the requested role, to Teacher or Student
// only; Admin accounts are created by an admin, never approved into.
func parseAdminApprove(errs *utils.Errors, raw any) *model.UserRole {
	// No body is a plain approval, as before this route took one.
	if raw == nil || raw == utils.Missing {
		return nil
	}
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return nil
	}
	role, _ := errs.Enum(obj, body, "role", optional, "student", "teacher")
	if errs.Len() > 0 || role == nil {
		return nil
	}
	r := model.RoleFromAPI(*role)
	return &r
}

// csvMaxLen bounds the CSV text one import may carry. The row cap in
// service.ParseImportCSV is the real limit; this only stops a request
// from spending memory on text that cannot be a 500-row file of names,
// addresses, ID numbers and roles (that is some tens of kilobytes).
const csvMaxLen = 1 << 20

// parseAdminImport reads a bulk user import. The CSV arrives as a string
// in the JSON body, not as a file upload: the browser reads the file
// with File.text() and posts it, which keeps the import on the same body
// pipeline (and the same pydantic-shaped errors) as every other route.
func parseAdminImport(errs *utils.Errors, raw any) string {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return ""
	}
	csv, _ := errs.Str(obj, body, "csv", utils.StrRule{Field: required, MinLen: 1, MaxLen: csvMaxLen,
		After: notEmpty("A CSV file is required.")})
	if errs.Len() > 0 {
		return ""
	}
	return *csv
}

// parseAdminChangeRole reads the new role of an existing account. All
// three roles are allowed, unlike a registration (which never makes an
// admin): here an admin is choosing it deliberately.
func parseAdminChangeRole(errs *utils.Errors, raw any) model.UserRole {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return ""
	}
	role, _ := errs.Enum(obj, body, "role", required, roleValues...)
	if role == nil {
		return ""
	}
	return model.RoleFromAPI(*role)
}

func parseLogin(errs *utils.Errors, raw any) (email, password string) {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return "", ""
	}
	e, _ := errs.Email(obj, body, "email", required)
	p, _ := errs.Str(obj, body, "password", utils.StrRule{Field: required, MinLen: 8})
	if errs.Len() > 0 {
		return "", ""
	}
	return *e, *p
}

func boolOr(v *bool, def bool) bool {
	if v == nil {
		return def
	}
	return *v
}

// updateFields collects the fields an update body sets.
type updateFields map[string]any

func (u updateFields) str(name string, v *string, set, nullable bool) {
	if !set || (v == nil && !nullable) {
		return
	}
	if v == nil {
		u[name] = nil
		return
	}
	u[name] = *v
}

func (u updateFields) boolean(name string, v *bool, set, nullable bool) {
	switch {
	case !set || (v == nil && !nullable):
	case v == nil:
		u[name] = nil
	default:
		u[name] = *v
	}
}

// strippedOrNil is the description validator: surrounding whitespace
// removed, and an empty result stored as null.
func strippedOrNil(v *string) *string {
	if v == nil || *v == "" {
		return nil
	}
	return v
}

// trimmedLen trims a value and checks its length in characters, with the
// PRD's message (e.g. "Name must be 3 to 80 characters.").
func trimmedLen(label string, minLen, maxLen int) func(string) (string, error) {
	return func(v string) (string, error) {
		v = strings.TrimFunc(v, isPySpace)
		if n := utf8.RuneCountInString(v); n < minLen || n > maxLen {
			return "", fmt.Errorf("%s must be %d to %d characters.", label, minLen, maxLen)
		}
		return v, nil
	}
}

// dateField reads a "YYYY-MM-DD" date.
func dateField(errs *utils.Errors, obj map[string]any, name string, f utils.Field) *time.Time {
	v, set := errs.Str(obj, body, name, utils.StrRule{Field: f})
	if !set || v == nil {
		return nil
	}
	d, err := time.Parse(time.DateOnly, strings.TrimSpace(*v))
	if err != nil {
		errs.Add("date_parsing", []any{"body", name}, "Input should be a valid date in YYYY-MM-DD format", *v, nil)
		return nil
	}
	return &d
}

// parseClass is a class's fields (PRD p.6): name 3–80, description up to
// 300, start and end dates (end on or after start), and the owner, which
// the admin screens must name.
func parseClass(errs *utils.Errors, raw any, ownerRequired bool) service.ClassInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.ClassInput{}
	}
	name, _ := errs.Str(obj, body, "name", utils.StrRule{Field: required, After: trimmedLen("Name", 3, 80)})
	desc, _ := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: 300, After: pyStripped})
	start := dateField(errs, obj, "start_date", required)
	end := dateField(errs, obj, "end_date", required)
	ownerField := optionalNil
	if ownerRequired {
		ownerField = required
	}
	owner, _ := errs.UUID(obj, body, "owner_id", ownerField)
	if start != nil && end != nil && end.Before(*start) {
		errs.Add("value_error", []any{"body", "end_date"}, "Value error, End date must be on or after the start date.",
			model.FormatDate(*end), map[string]any{"error": map[string]any{}})
	}
	if errs.Len() > 0 {
		return service.ClassInput{}
	}
	return service.ClassInput{Name: *name, Description: strippedOrNil(desc), StartDate: *start, EndDate: *end, OwnerID: owner}
}

// parseClassCopy is a class copy (PRD p.6, TS-2, AS-5): the class fields
// with parseClass's rules. A body without "description" keeps the
// source's (the teacher's Copy modal has no description field); with it,
// even null or blank, the body's value is used (the admin's prefilled
// form).
func parseClassCopy(errs *utils.Errors, raw any, ownerRequired bool) service.CopyInput {
	in := parseClass(errs, raw, ownerRequired)
	obj, _ := raw.(map[string]any)
	_, has := obj["description"]
	return service.CopyInput{ClassInput: in, KeepDescription: !has}
}

// parseTaskCreate is a new task (PRD p.6–7): title 3–120, instructions
// (rich-text HTML, required: the service cleans it and refuses it empty),
// optional due date, and a tutor agent, which is required.
func parseTaskCreate(errs *utils.Errors, raw any) service.TaskInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.TaskInput{}
	}
	title, _ := errs.Str(obj, body, "title", utils.StrRule{Field: required, After: trimmedLen("Title", 3, 120)})
	desc, _ := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: service.MaxInstructionsLen, After: pyStripped})
	due, _ := errs.DateTime(obj, body, "due_date", optionalNil)
	agentID, _ := errs.UUID(obj, body, "agent_id", required)
	if errs.Len() > 0 {
		return service.TaskInput{}
	}
	return service.TaskInput{Title: *title, Description: strippedOrNil(desc), DueDate: due, AgentID: *agentID}
}

// parseTaskUpdate is the fields an update sets. The agent cannot be
// cleared: a task always has one.
func parseTaskUpdate(errs *utils.Errors, raw any) map[string]any {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return nil
	}
	f := updateFields{}
	title, set := errs.Str(obj, body, "title", utils.StrRule{Field: optional, After: trimmedLen("Title", 3, 120)})
	f.str("title", title, set, false)
	desc, set := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: service.MaxInstructionsLen, After: pyStripped})
	f.str("description", strippedOrNil(desc), set, true)
	due, set := errs.DateTime(obj, body, "due_date", optionalNil)
	if set {
		if due == nil {
			f["due_date"] = nil
		} else {
			f["due_date"] = *due
		}
	}
	active, set := errs.Bool(obj, body, "is_active", optional)
	f.boolean("is_active", active, set, false)
	if agentID, set := errs.UUID(obj, body, "agent_id", optional); set && agentID != nil {
		f["agent_id"] = *agentID
	}
	// The updated_at the form loaded (PRD p.35 edit conflict, WP-13);
	// optional for older clients.
	if at, set := errs.DateTime(obj, body, service.ExpectedUpdatedAt, optional); set && at != nil {
		f[service.ExpectedUpdatedAt] = *at
	}
	return f
}

// MaxMessageChars is the longest student message (PRD p.24 "Message
// length": up to 4,000 characters).
const MaxMessageChars = 4000

const msgMessageTooLong = "Value error, Messages can be up to 4,000 characters."

// maxMessageImages is the most images one message may carry (D-031 Q-1).
const maxMessageImages = 3

// sendRequest is a student's message in a task chat: the last item of
// "messages" (the shape the web app has always sent) and the images
// uploaded for it. A "system_prompt" is ignored: only the task's tutor
// agent sets the prompt (Go rule 4, D-031 Q-5).
type sendRequest struct {
	Content  string
	ImageIDs []uuid.UUID
}

func parseSendRequest(errs *utils.Errors, raw any) sendRequest {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return sendRequest{}
	}
	var req sendRequest
	if items, ok := errs.List(obj, body, "messages", required, 200); ok {
		if len(items) == 0 {
			errs.Add("too_short", []any{"body", "messages"}, "List should have at least 1 item after validation, not 0",
				items, map[string]any{"field_type": "List", "min_length": 1, "actual_length": 0})
		}
		for i, it := range items {
			loc := []any{"body", "messages", i}
			m, ok := errs.NestedObject(loc, it)
			if !ok {
				continue
			}
			errs.Str(m, loc, "role", utils.StrRule{Field: required})
			content, _ := errs.Str(m, loc, "content", utils.StrRule{Field: required, After: pyStripped})
			if content == nil || i != len(items)-1 {
				continue
			}
			switch n := utf8.RuneCountInString(*content); {
			case n == 0:
				errs.Add("string_too_short", append(loc, "content"), "String should have at least 1 character",
					*content, map[string]any{"min_length": 1})
			case n > MaxMessageChars:
				errs.Add("value_error", append(loc, "content"), msgMessageTooLong, *content,
					map[string]any{"error": map[string]any{}})
			default:
				req.Content = *content
			}
		}
		if len(items) > 200 {
			errs.ListTooLong([]any{"body", "messages"}, items, 200)
		}
	}
	if items, ok := errs.List(obj, body, "image_ids", optional, maxMessageImages); ok {
		for i, it := range items {
			s, isStr := it.(string)
			if !isStr {
				errs.Add("uuid_type", []any{"body", "image_ids", i}, "UUID input should be a string, bytes or UUID object", it, nil)
				continue
			}
			if id, ok := errs.ParseUUID([]any{"body", "image_ids", i}, s); ok {
				req.ImageIDs = append(req.ImageIDs, id)
			}
		}
		if len(items) > maxMessageImages {
			errs.ListTooLong([]any{"body", "image_ids"}, items, maxMessageImages)
		}
	}
	return req
}

// agentSectionMax bounds each prompt section; together they stay far
// below any model's context.
const agentSectionMax = 4000

func parseAgentInput(errs *utils.Errors, raw any) service.AgentInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.AgentInput{}
	}
	name, _ := errs.Str(obj, body, "name", utils.StrRule{Field: required, MaxLen: 120, After: notEmpty("Enter an agent name.")})
	desc, _ := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: 300, After: pyStripped})
	persona, _ := errs.Str(obj, body, "persona", utils.StrRule{Field: required, MaxLen: agentSectionMax, After: notEmpty("Describe the persona.")})
	section := func(name string) string {
		v, _ := errs.Str(obj, body, name, utils.StrRule{Field: optionalNil, MaxLen: agentSectionMax, After: pyStripped})
		if v == nil {
			return ""
		}
		return *v
	}
	approach, guardrails, style := section("approach"), section("guardrails"), section("response_style")
	webSearch, _ := errs.Bool(obj, body, "web_search", optionalNil)
	webFetch, _ := errs.Bool(obj, body, "web_fetch", optionalNil)
	if errs.Len() > 0 {
		return service.AgentInput{}
	}
	return service.AgentInput{Name: *name, Description: strippedOrNil(desc), Persona: *persona,
		Approach: approach, Guardrails: guardrails, ResponseStyle: style, WebSearch: webSearch, WebFetch: webFetch}
}

// parseInviteRenew reads an optional {"renew": true}; no body at all is
// the same as false.
func parseInviteRenew(errs *utils.Errors, raw any) bool {
	if raw == nil || raw == utils.Missing {
		return false
	}
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return false
	}
	renew, _ := errs.Bool(obj, body, "renew", optional)
	return boolOr(renew, false)
}

func parseJoinCode(errs *utils.Errors, raw any) string {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return ""
	}
	code, _ := errs.Str(obj, body, "code", utils.StrRule{Field: required, MaxLen: 32, After: notEmpty("Enter the invitation code.")})
	if errs.Len() > 0 {
		return ""
	}
	return *code
}
