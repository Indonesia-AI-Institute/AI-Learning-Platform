package handler

import (
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository/llm"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/service"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// Request bodies, validated field by field in the order the Python pydantic
// schemas declare them (src/backend/schemas), with the same limits and
// messages.

var (
	required    = utils.Field{}
	optional    = utils.Field{Optional: true}
	optionalNil = utils.Field{Optional: true, Nullable: true}
	body        = []any{"body"}
)

// idNumberRule is the school-issued teacher/student/admin ID a
// registration carries for the approving admin to check.
var idNumberRule = utils.StrRule{Field: required, MaxLen: 64, After: notEmpty("ID number is required.")}

// passwordMaxLen bounds what is hashed; bcrypt-sha256 accepts any length,
// so this only caps the work a single request can cause.
const passwordMaxLen = 128

func parseRegister(errs *utils.Errors, raw any) service.RegisterInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.RegisterInput{}
	}
	name, _ := errs.Str(obj, body, "full_name", utils.StrRule{Field: required, MinLen: 1, MaxLen: 255,
		After: notEmpty("Full name is required.")})
	email, _ := errs.Email(obj, body, "email", required)
	password, _ := errs.Str(obj, body, "password", utils.StrRule{Field: required, MinLen: 8, MaxLen: passwordMaxLen})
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
	n, _ := errs.Str(obj, body, "new_password", utils.StrRule{Field: required, MinLen: 8, MaxLen: passwordMaxLen})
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
	name, _ := errs.Str(obj, body, "full_name", utils.StrRule{Field: required, MinLen: 1, MaxLen: 255,
		After: notEmpty("Full name is required.")})
	email, _ := errs.Email(obj, body, "email", required)
	idNumber, _ := errs.Str(obj, body, "id_number", idNumberRule)
	password, _ := errs.Str(obj, body, "password", utils.StrRule{Field: required, MinLen: 8, MaxLen: passwordMaxLen})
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
	name, _ := errs.Str(obj, body, "full_name", utils.StrRule{Field: required, MinLen: 1, MaxLen: 255,
		After: notEmpty("Full name is required.")})
	email, _ := errs.Email(obj, body, "email", required)
	role, _ := errs.Enum(obj, body, "role", required, "student", "teacher", "admin")
	idNumber, _ := errs.Str(obj, body, "id_number", utils.StrRule{Field: optionalNil, MaxLen: 64, After: pyStripped})
	if errs.Len() > 0 {
		return service.RegisterInput{}
	}
	if idNumber != nil && *idNumber == "" {
		idNumber = nil
	}
	return service.RegisterInput{FullName: *name, Email: *email, Role: model.RoleFromAPI(*role), IDNumber: idNumber}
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

func parseCourseCreate(errs *utils.Errors, raw any) service.CourseInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.CourseInput{}
	}
	title, _ := errs.Str(obj, body, "title", utils.StrRule{Field: required, MaxLen: 255,
		After: notEmpty("Course title is required and cannot be empty.")})
	desc, _ := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: 5000})
	active, _ := errs.Bool(obj, body, "is_active", optional)
	teacherID, _ := errs.UUID(obj, body, "teacher_id", optionalNil)
	if errs.Len() > 0 {
		return service.CourseInput{}
	}
	return service.CourseInput{Title: *title, Description: desc, IsActive: boolOr(active, true), TeacherID: teacherID}
}

// updateFields collects the fields an update body sets. A null is stored
// where the column allows it, as the Python backend does (a null
// is_active makes a class inactive); otherwise it is ignored, where the
// Python backend failed with a 500.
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

func parseCourseUpdate(errs *utils.Errors, raw any) map[string]any {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return nil
	}
	f := updateFields{}
	title, set := errs.Str(obj, body, "title", utils.StrRule{Field: optionalNil, MaxLen: 255,
		After: notEmpty("Course title cannot be empty.")})
	f.str("title", title, set, false)
	desc, set := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: 5000})
	f.str("description", desc, set, true)
	// courses.is_active allows NULL, but the Python backend cannot read a
	// course back once it is NULL (its response model needs a bool), so
	// a null here is ignored rather than stored.
	active, set := errs.Bool(obj, body, "is_active", optionalNil)
	f.boolean("is_active", active, set, false)
	return f
}

func parseClassCreate(errs *utils.Errors, raw any) service.ClassInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.ClassInput{}
	}
	name, _ := errs.Str(obj, body, "name", utils.StrRule{Field: required, MaxLen: 255,
		After: notEmpty("Class name is required and cannot be empty.")})
	desc, _ := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: 5000})
	courseID, _ := errs.Str(obj, body, "course_id", utils.StrRule{Field: required})
	active, _ := errs.Bool(obj, body, "is_active", optional)
	if errs.Len() > 0 {
		return service.ClassInput{}
	}
	return service.ClassInput{Name: *name, Description: desc, CourseID: *courseID, IsActive: boolOr(active, true)}
}

func parseClassUpdate(errs *utils.Errors, raw any) map[string]any {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return nil
	}
	f := updateFields{}
	name, set := errs.Str(obj, body, "name", utils.StrRule{Field: optionalNil, MaxLen: 255,
		After: notEmpty("Class name cannot be empty.")})
	f.str("name", name, set, false)
	desc, set := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: 5000})
	f.str("description", desc, set, true)
	active, set := errs.Bool(obj, body, "is_active", optionalNil)
	f.boolean("is_active", active, set, true)
	return f
}

// strippedOrNil is the task schemas' description validator: surrounding
// whitespace removed, and an empty result stored as null.
func strippedOrNil(v *string) *string {
	if v == nil || *v == "" {
		return nil
	}
	return v
}

func parseTaskCreate(errs *utils.Errors, raw any) service.TaskInput {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return service.TaskInput{}
	}
	title, _ := errs.Str(obj, body, "title", utils.StrRule{Field: required, MaxLen: 255,
		After: notEmpty("Task title is required and cannot be empty.")})
	desc, _ := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: 5000, After: pyStripped})
	due, _ := errs.DateTime(obj, body, "due_date", optionalNil)
	active, _ := errs.Bool(obj, body, "is_active", optional)
	agentID, _ := errs.UUID(obj, body, "agent_id", optionalNil)
	if errs.Len() > 0 {
		return service.TaskInput{}
	}
	return service.TaskInput{Title: *title, Description: strippedOrNil(desc), DueDate: due, IsActive: boolOr(active, true),
		AgentID: agentID}
}

func parseTaskUpdate(errs *utils.Errors, raw any) (map[string]any, *string, bool) {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return nil, nil, false
	}
	f := updateFields{}
	title, set := errs.Str(obj, body, "title", utils.StrRule{Field: optionalNil, MaxLen: 255,
		After: notEmpty("Task title cannot be empty.")})
	f.str("title", title, set, false)
	desc, set := errs.Str(obj, body, "description", utils.StrRule{Field: optionalNil, MaxLen: 5000, After: pyStripped})
	f.str("description", strippedOrNil(desc), set, true)
	due, set := errs.DateTime(obj, body, "due_date", optionalNil)
	if set {
		if due == nil {
			f["due_date"] = nil
		} else {
			f["due_date"] = *due
		}
	}
	active, set := errs.Bool(obj, body, "is_active", optionalNil)
	f.boolean("is_active", active, set, false)
	classID, classSet := errs.Str(obj, body, "class_id", utils.StrRule{Field: optionalNil})
	if classSet && classID == nil {
		f["class_id"] = nil
	}
	// agent_id null puts the task back on the default agent.
	if agentID, set := errs.UUID(obj, body, "agent_id", optionalNil); set {
		if agentID == nil {
			f["agent_id"] = nil
		} else {
			f["agent_id"] = *agentID
		}
	}
	return f, classID, classSet
}

func parseEnrollmentCreate(errs *utils.Errors, raw any) [16]byte {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return [16]byte{}
	}
	id, _ := errs.UUID(obj, body, "class_id", required)
	if id == nil {
		return [16]byte{}
	}
	return *id
}

// chatRequest is ChatRequest: the conversation and an optional extra
// system prompt.
type chatRequest struct {
	Messages     []llm.Message
	SystemPrompt *string
}

func parseChatRequest(errs *utils.Errors, raw any) chatRequest {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return chatRequest{}
	}
	var req chatRequest
	if items, ok := errs.List(obj, body, "messages", required, 200); ok {
		for i, it := range items {
			loc := []any{"body", "messages", i}
			m, ok := errs.NestedObject(loc, it)
			if !ok {
				continue
			}
			role, _ := errs.Str(m, loc, "role", utils.StrRule{Field: required})
			content, _ := errs.Str(m, loc, "content", utils.StrRule{Field: required, MinLen: 1, MaxLen: 8000})
			if role != nil && content != nil {
				req.Messages = append(req.Messages, llm.Message{Role: *role, Content: *content})
			}
		}
		if len(items) > 200 {
			errs.ListTooLong([]any{"body", "messages"}, items, 200)
		}
	}
	req.SystemPrompt, _ = errs.Str(obj, body, "system_prompt", utils.StrRule{Field: optionalNil, MaxLen: 4000})
	return req
}

func parseSessionCreate(errs *utils.Errors, raw any) *string {
	obj, ok := errs.BodyObject(raw)
	if !ok {
		return nil
	}
	title, _ := errs.Str(obj, body, "title", utils.StrRule{Field: optionalNil, MaxLen: 255})
	return title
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
	if errs.Len() > 0 {
		return service.AgentInput{}
	}
	return service.AgentInput{Name: *name, Description: strippedOrNil(desc), Persona: *persona,
		Approach: approach, Guardrails: guardrails, ResponseStyle: style}
}
