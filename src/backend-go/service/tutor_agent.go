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
}

// TutorAgentService manages tutor agents (admin) and resolves the agent a
// task's chats use.
type TutorAgentService struct {
	agents repository.TutorAgentRepository
}

func NewTutorAgentService(agents repository.TutorAgentRepository) *TutorAgentService {
	return &TutorAgentService{agents: agents}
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

func (s *TutorAgentService) Create(ctx context.Context, admin *model.User, in AgentInput) (*model.TutorAgent, error) {
	now := utils.Now()
	a := &model.TutorAgent{
		ID: uuid.New(), Name: in.Name, Description: in.Description, Persona: in.Persona, Approach: in.Approach,
		Guardrails: in.Guardrails, ResponseStyle: in.ResponseStyle, OwnerID: &admin.ID, IsShared: true,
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
	err := s.agents.Update(ctx, id, map[string]any{
		"name": in.Name, "description": in.Description, "persona": in.Persona, "approach": in.Approach,
		"guardrails": in.Guardrails, "response_style": in.ResponseStyle, "updated_at": utils.Now(),
	})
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
	const suffix = " (copy)"
	name := []rune(src.Name)
	if keep := agentNameMax - len([]rune(suffix)); len(name) > keep {
		name = name[:keep]
	}
	return s.Create(ctx, admin, AgentInput{
		Name: string(name) + suffix, Description: src.Description, Persona: src.Persona,
		Approach: src.Approach, Guardrails: src.Guardrails, ResponseStyle: src.ResponseStyle,
	})
}

// CheckUsable is whether the user may attach the agent to a task: it must
// exist and be shared, theirs, or the user an admin.
func (s *TutorAgentService) CheckUsable(ctx context.Context, user *model.User, id uuid.UUID) error {
	a, err := s.agents.Get(ctx, id)
	if err != nil {
		return err
	}
	if a == nil || !(a.IsShared || user.Role == model.RoleAdmin || (a.OwnerID != nil && *a.OwnerID == user.ID)) {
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
