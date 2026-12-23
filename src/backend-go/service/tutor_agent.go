package service

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

const (
	agentNameMax = model.AgentNameMax
	msgNoAgent   = "Tutor agent not found."
	// The PRD's name rule (p.8: "unique within its visibility"), D-043 Q-e.
	msgSharedNameTaken  = "An agent with this name already exists."
	msgPrivateNameTaken = "You already have an agent with this name."
)

// AgentInput is the editable part of a tutor agent, already validated by
// the HTTP layer.
type AgentInput struct {
	Name          string
	Description   *string
	Persona       string
	Approach      string
	Guardrails    string
	ResponseStyle string
	// WebSearch and WebFetch are the agent's tool switches (AGENT-FIELDS,
	// D-035); nil on an edit keeps them, on a create is off.
	WebSearch *bool
	WebFetch  *bool
}

// TutorAgentService manages tutor agents (admin: Shared; teacher: their
// own Private ones) and resolves the agent a
// task's chats use.
type TutorAgentService struct {
	agents  repository.TutorAgentRepository
	classes repository.ClassRepository
}

// SetClasses lets Usable answer for a class (the task form's picker).
func (s *TutorAgentService) SetClasses(c repository.ClassRepository) { s.classes = c }

func NewTutorAgentService(agents repository.TutorAgentRepository) *TutorAgentService {
	return &TutorAgentService{agents: agents}
}

// Visibility is the agent's visibility for analytics: shared or private
// (PRD p.10), empty when it cannot be read.
func (s *TutorAgentService) Visibility(ctx context.Context, id uuid.UUID) string {
	a, err := s.agents.Get(ctx, id)
	if err != nil || a == nil {
		return ""
	}
	if a.IsShared {
		return "shared"
	}
	return "private"
}

func (s *TutorAgentService) List(ctx context.Context) ([]repository.AgentRow, error) {
	return s.agents.List(ctx)
}

// Usable is what may be attached to a task. For a class (the task form):
// Shared agents plus the class owner's Private ones (PRD p.8), for anyone
// who manages the class. Without one: shared ones plus the user's own,
// and every agent for an admin.
func (s *TutorAgentService) Usable(ctx context.Context, user *model.User, classID *uuid.UUID) ([]repository.AgentRow, error) {
	if classID != nil && s.classes != nil {
		c, err := s.classes.Get(ctx, *classID)
		if err != nil {
			return nil, err
		}
		if c == nil {
			return nil, valueErr(msgNoClass)
		}
		if !user.Manages(c) {
			return nil, permissionErr("You do not own this class.")
		}
		return s.agents.ListUsable(ctx, c.OwnerID)
	}
	if user.Role == model.RoleAdmin {
		return s.agents.List(ctx)
	}
	return s.agents.ListUsable(ctx, user.ID)
}

// checkName refuses a name another agent in the same visibility has
// (PRD p.8): Shared among Shared, Private among the owner's.
func (s *TutorAgentService) checkName(ctx context.Context, name string, shared bool, owner, except uuid.UUID) error {
	taken, err := s.agents.ScopeNames(ctx, shared, owner, except)
	if err != nil {
		return err
	}
	if taken[model.AgentNameKey(name)] {
		return nameTaken(shared)
	}
	return nil
}

func nameTaken(shared bool) error {
	if shared {
		return conflictErr(msgSharedNameTaken)
	}
	return conflictErr(msgPrivateNameTaken)
}

// uniqueName is name, or "<name> (2)" ... when the visibility has it.
func (s *TutorAgentService) uniqueName(ctx context.Context, name string, shared bool, owner uuid.UUID) (string, error) {
	taken, err := s.agents.ScopeNames(ctx, shared, owner, uuid.Nil)
	if err != nil {
		return "", err
	}
	return model.UniqueAgentName(name, taken), nil
}

// Create makes a Shared agent owned by the admin (PRD p.8: admin agents
// are Shared).
func (s *TutorAgentService) Create(ctx context.Context, admin *model.User, in AgentInput) (*model.TutorAgent, error) {
	return s.create(ctx, admin, in, true)
}

func (s *TutorAgentService) create(ctx context.Context, owner *model.User, in AgentInput, shared bool) (*model.TutorAgent, error) {
	if err := s.checkName(ctx, in.Name, shared, owner.ID, uuid.Nil); err != nil {
		return nil, err
	}
	now := utils.Now()
	a := &model.TutorAgent{
		ID: uuid.New(), Name: in.Name, Description: in.Description, Persona: in.Persona, Approach: in.Approach,
		Guardrails: in.Guardrails, ResponseStyle: in.ResponseStyle, OwnerID: &owner.ID, IsShared: shared,
		WebSearch: in.WebSearch != nil && *in.WebSearch, WebFetch: in.WebFetch != nil && *in.WebFetch,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.agents.Create(ctx, a); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, nameTaken(shared)
		}
		return nil, err
	}
	// Number is assigned by the database.
	return s.get(ctx, a.ID)
}

func (s *TutorAgentService) Update(ctx context.Context, id uuid.UUID, in AgentInput) (*model.TutorAgent, error) {
	cur, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	var owner uuid.UUID
	if cur.OwnerID != nil {
		owner = *cur.OwnerID
	}
	if err := s.checkName(ctx, in.Name, cur.IsShared, owner, id); err != nil {
		return nil, err
	}
	cols := map[string]any{
		"name": in.Name, "description": in.Description, "persona": in.Persona, "approach": in.Approach,
		"guardrails": in.Guardrails, "response_style": in.ResponseStyle, "updated_at": utils.Now(),
	}
	if in.WebSearch != nil {
		cols["web_search"] = *in.WebSearch
	}
	if in.WebFetch != nil {
		cols["web_fetch"] = *in.WebFetch
	}
	if err := s.agents.Update(ctx, id, cols); err != nil {
		if errors.Is(err, gorm.ErrDuplicatedKey) {
			return nil, nameTaken(cur.IsShared)
		}
		return nil, err
	}
	return s.get(ctx, id)
}

func (s *TutorAgentService) Delete(ctx context.Context, id uuid.UUID) error {
	err := s.agents.Delete(ctx, id)
	var inUse *repository.AgentInUseError
	switch {
	case errors.As(err, &inUse):
		return conflictErr("This agent is used by " + plural(inUse.N, "task", "tasks") +
			". Give those tasks another agent first.")
	case errors.Is(err, repository.ErrDefaultAgent):
		return conflictErr("The default agent cannot be deleted. Make another agent the default first.")
	case errors.Is(err, gorm.ErrRecordNotFound):
		return valueErr(msgNoAgent)
	}
	return err
}

// MakeDefault makes the agent the one new tasks start with, and shares it
// with every teacher. Existing tasks keep their agent.
func (s *TutorAgentService) MakeDefault(ctx context.Context, id uuid.UUID) error {
	if err := s.agents.MakeDefault(ctx, id); errors.Is(err, gorm.ErrRecordNotFound) {
		return valueErr(msgNoAgent)
	} else if errors.Is(err, gorm.ErrDuplicatedKey) {
		// A Private agent made default becomes Shared: a Shared agent
		// already has its name.
		return conflictErr(msgSharedNameTaken)
	} else if err != nil {
		return err
	}
	return nil
}

// Duplicate copies an agent's instructions into a new shared agent owned by
// the admin, named "<name> (copy)", then " (2)" ... when that is taken.
func (s *TutorAgentService) Duplicate(ctx context.Context, admin *model.User, id uuid.UUID) (*model.TutorAgent, error) {
	src, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.createCopy(ctx, admin, src, true)
}

// createCopy is create with copyInput(src) under a name free in the
// visibility.
func (s *TutorAgentService) createCopy(ctx context.Context, owner *model.User, src *model.TutorAgent, shared bool) (*model.TutorAgent, error) {
	in := copyInput(src)
	name, err := s.uniqueName(ctx, in.Name, shared, owner.ID)
	if err != nil {
		return nil, err
	}
	in.Name = name
	return s.create(ctx, owner, in, shared)
}

// copyInput is src's text under the name "<name> (copy)", cut to fit.
func copyInput(src *model.TutorAgent) AgentInput {
	const suffix = " (copy)"
	name := []rune(src.Name)
	if keep := agentNameMax - len([]rune(suffix)); len(name) > keep {
		name = name[:keep]
	}
	return AgentInput{
		Name: string(name) + suffix, Description: src.Description, Persona: src.Persona,
		Approach: src.Approach, Guardrails: src.Guardrails, ResponseStyle: src.ResponseStyle,
		WebSearch: &src.WebSearch, WebFetch: &src.WebFetch,
	}
}

// A teacher's own agents (PRD T-15, D-025): always Private, seen and
// changed only by the teacher who made them. Admins keep /admin/agents.

const (
	msgSharedAgent  = "Only an admin can change a Shared agent."
	msgTeachersOnly = "Only teachers create Private agents. Admins manage agents on the Tutor agents page."
)

// CreateMine makes a Private agent owned by the teacher.
func (s *TutorAgentService) CreateMine(ctx context.Context, teacher *model.User, in AgentInput) (*model.TutorAgent, error) {
	if teacher.Role != model.RoleTeacher {
		return nil, permissionErr(msgTeachersOnly)
	}
	return s.create(ctx, teacher, in, false)
}

// UpdateMine changes one of the teacher's own Private agents.
func (s *TutorAgentService) UpdateMine(ctx context.Context, teacher *model.User, id uuid.UUID, in AgentInput) (*model.TutorAgent, error) {
	if err := s.mine(ctx, teacher, id); err != nil {
		return nil, err
	}
	return s.Update(ctx, id, in)
}

// DeleteMine deletes one of the teacher's own Private agents; still
// refused while a task uses it.
func (s *TutorAgentService) DeleteMine(ctx context.Context, teacher *model.User, id uuid.UUID) error {
	if err := s.mine(ctx, teacher, id); err != nil {
		return err
	}
	return s.Delete(ctx, id)
}

// DuplicateMine copies any agent the teacher can see (Shared or their own)
// into a new Private agent of theirs (D-025 Q-2).
func (s *TutorAgentService) DuplicateMine(ctx context.Context, teacher *model.User, id uuid.UUID) (*model.TutorAgent, error) {
	if teacher.Role != model.RoleTeacher {
		return nil, permissionErr(msgTeachersOnly)
	}
	src, err := s.agents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if src == nil || !(src.IsShared || agentOwnedBy(src, teacher)) {
		return nil, valueErr(msgNoAgent)
	}
	return s.createCopy(ctx, teacher, src, false)
}

// mine is nil when id is the teacher's own Private agent. Another
// teacher's Private agent is "not found", so its existence is not
// revealed; a Shared one is refused by name.
func (s *TutorAgentService) mine(ctx context.Context, teacher *model.User, id uuid.UUID) error {
	if teacher.Role != model.RoleTeacher {
		return permissionErr(msgTeachersOnly)
	}
	a, err := s.agents.Get(ctx, id)
	if err != nil {
		return err
	}
	switch {
	case a == nil:
		return valueErr(msgNoAgent)
	case a.IsShared:
		return permissionErr(msgSharedAgent)
	case !agentOwnedBy(a, teacher):
		return valueErr(msgNoAgent)
	}
	return nil
}

func agentOwnedBy(a *model.TutorAgent, u *model.User) bool {
	return a.OwnerID != nil && *a.OwnerID == u.ID
}

// CheckUsable is whether the agent may be a task's in a class owned by
// classOwner (PRD p.8: "a Shared agent or one of the owner's Private
// agents"), for a teacher and an admin alike (WP-17, D-043 Q-f): it must
// exist and be Shared or classOwner's.
func (s *TutorAgentService) CheckUsable(ctx context.Context, classOwner uuid.UUID, id uuid.UUID) error {
	a, err := s.agents.Get(ctx, id)
	if err != nil {
		return err
	}
	if a == nil || !(a.IsShared || (a.OwnerID != nil && *a.OwnerID == classOwner)) {
		return valueErr(msgNoAgent)
	}
	return nil
}

// Resolve is the agent a task's chats use: the task's own, or the default
// when it names none or its agent is gone. Nil only if there is no default
// either, and the caller then keeps the built-in prompt.
func (s *TutorAgentService) Resolve(ctx context.Context, id *uuid.UUID) (*model.TutorAgent, error) {
	if id != nil {
		a, err := s.agents.Get(ctx, *id)
		if err != nil || a != nil {
			return a, err
		}
	}
	return s.agents.Default(ctx)
}

func (s *TutorAgentService) get(ctx context.Context, id uuid.UUID) (*model.TutorAgent, error) {
	a, err := s.agents.Get(ctx, id)
	if err != nil {
		return nil, err
	}
	if a == nil {
		return nil, valueErr(msgNoAgent)
	}
	return a, nil
}
