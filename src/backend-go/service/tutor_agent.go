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
	agentNameMax = 120
	msgNoAgent   = "Tutor agent not found."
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
	agents repository.TutorAgentRepository
}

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

// Usable is what the user may attach to a task: every agent for an admin,
// shared ones plus their own for a teacher.
func (s *TutorAgentService) Usable(ctx context.Context, user *model.User) ([]repository.AgentRow, error) {
	if user.Role == model.RoleAdmin {
		return s.agents.List(ctx)
	}
	return s.agents.ListUsable(ctx, user.ID)
}

// Create makes a Shared agent owned by the admin (PRD p.8: admin agents
// are Shared).
func (s *TutorAgentService) Create(ctx context.Context, admin *model.User, in AgentInput) (*model.TutorAgent, error) {
	return s.create(ctx, admin, in, true)
}

func (s *TutorAgentService) create(ctx context.Context, owner *model.User, in AgentInput, shared bool) (*model.TutorAgent, error) {
	now := utils.Now()
	a := &model.TutorAgent{
		ID: uuid.New(), Name: in.Name, Description: in.Description, Persona: in.Persona, Approach: in.Approach,
		Guardrails: in.Guardrails, ResponseStyle: in.ResponseStyle, OwnerID: &owner.ID, IsShared: shared,
		WebSearch: in.WebSearch != nil && *in.WebSearch, WebFetch: in.WebFetch != nil && *in.WebFetch,
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.agents.Create(ctx, a); err != nil {
		return nil, err
	}
	// Number is assigned by the database.
	return s.get(ctx, a.ID)
}

func (s *TutorAgentService) Update(ctx context.Context, id uuid.UUID, in AgentInput) (*model.TutorAgent, error) {
	if _, err := s.get(ctx, id); err != nil {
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
	err := s.agents.Update(ctx, id, cols)
	if err != nil {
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
	} else if err != nil {
		return err
	}
	return nil
}

// Duplicate copies an agent's instructions into a new shared agent owned by
// the admin, named "<name> (copy)".
func (s *TutorAgentService) Duplicate(ctx context.Context, admin *model.User, id uuid.UUID) (*model.TutorAgent, error) {
	src, err := s.get(ctx, id)
	if err != nil {
		return nil, err
	}
	return s.create(ctx, admin, copyInput(src), true)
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
	return s.create(ctx, teacher, copyInput(src), false)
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

// CheckUsable is whether the user may attach the agent to a task: it must
// exist and be shared, theirs, or the user an admin.
func (s *TutorAgentService) CheckUsable(ctx context.Context, user *model.User, id uuid.UUID) error {
	a, err := s.agents.Get(ctx, id)
	if err != nil {
		return err
	}
	if a == nil || !(a.IsShared || user.Role == model.RoleAdmin || agentOwnedBy(a, user)) {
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
