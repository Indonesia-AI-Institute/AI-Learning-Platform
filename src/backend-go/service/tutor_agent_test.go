package service

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

// memAgents is an in-memory TutorAgentRepository with the real one's rules
// for the default agent.
type memAgents struct {
	repository.TutorAgentRepository
	byID map[uuid.UUID]*model.TutorAgent
	next int
}

func newMemAgents(agents ...*model.TutorAgent) *memAgents {
	m := &memAgents{byID: map[uuid.UUID]*model.TutorAgent{}}
	for _, a := range agents {
		m.next++
		a.Number = m.next
		m.byID[a.ID] = a
	}
	return m
}

func (m *memAgents) Get(_ context.Context, id uuid.UUID) (*model.TutorAgent, error) {
	if a, ok := m.byID[id]; ok {
		c := *a
		return &c, nil
	}
	return nil, nil
}

func (m *memAgents) Default(context.Context) (*model.TutorAgent, error) {
	for _, a := range m.byID {
		if a.IsDefault {
			c := *a
			return &c, nil
		}
	}
	return nil, nil
}

func (m *memAgents) Create(_ context.Context, a *model.TutorAgent) error {
	m.next++
	a.Number = m.next
	c := *a
	m.byID[a.ID] = &c
	return nil
}

func (m *memAgents) Update(_ context.Context, id uuid.UUID, f map[string]any) error {
	a := m.byID[id]
	for k, v := range f {
		switch k {
		case "name":
			a.Name = v.(string)
		case "description":
			a.Description, _ = v.(*string)
		case "persona":
			a.Persona = v.(string)
		case "approach":
			a.Approach = v.(string)
		case "guardrails":
			a.Guardrails = v.(string)
		case "response_style":
			a.ResponseStyle = v.(string)
		}
	}
	return nil
}

func (m *memAgents) MakeDefault(_ context.Context, id uuid.UUID) error {
	if _, ok := m.byID[id]; !ok {
		return gorm.ErrRecordNotFound
	}
	for _, a := range m.byID {
		a.IsDefault = a.ID == id
		if a.ID == id {
			a.IsShared = true
		}
	}
	return nil
}

func (m *memAgents) Delete(_ context.Context, id uuid.UUID) error {
	a, ok := m.byID[id]
	if !ok {
		return gorm.ErrRecordNotFound
	}
	if a.IsDefault {
		return repository.ErrDefaultAgent
	}
	delete(m.byID, id)
	return nil
}

var (
	testAdmin   = &model.User{ID: uuid.New(), Role: model.RoleAdmin, Status: model.StatusActive, FullName: "Ratna"}
	testTeacher = &model.User{ID: uuid.New(), Role: model.RoleTeacher, Status: model.StatusActive, FullName: "Hendra"}
)

func agentFixture() (*memAgents, *model.TutorAgent, *model.TutorAgent, *model.TutorAgent) {
	def := &model.TutorAgent{ID: uuid.New(), Name: "Default assistant", Persona: "p", IsShared: true, IsDefault: true}
	shared := &model.TutorAgent{ID: uuid.New(), Name: "Socratic tutor", Persona: "p", IsShared: true, OwnerID: &testAdmin.ID}
	private := &model.TutorAgent{ID: uuid.New(), Name: "English buddy", Persona: "p", OwnerID: &testTeacher.ID}
	return newMemAgents(def, shared, private), def, shared, private
}

// An agent an admin creates belongs to them and is shared with every teacher.
func TestCreateAgentIsSharedAndOwned(t *testing.T) {
	repo, _, _, _ := agentFixture()
	svc := NewTutorAgentService(repo)
	a, err := svc.Create(context.Background(), testAdmin, AgentInput{Name: "Writing coach", Persona: "You coach."})
	if err != nil {
		t.Fatal(err)
	}
	if !a.IsShared || a.IsDefault || a.OwnerID == nil || *a.OwnerID != testAdmin.ID || a.Number == 0 {
		t.Fatalf("created: %+v", a)
	}
}

// Making an agent the default moves the default and shares the agent: the
// design's note says a private agent becomes shared this way.
func TestMakeDefaultMovesTheDefaultAndShares(t *testing.T) {
	repo, def, _, private := agentFixture()
	svc := NewTutorAgentService(repo)
	if err := svc.MakeDefault(context.Background(), private.ID); err != nil {
		t.Fatal(err)
	}
	if repo.byID[def.ID].IsDefault || !repo.byID[private.ID].IsDefault || !repo.byID[private.ID].IsShared {
		t.Fatalf("default not moved: old=%+v new=%+v", repo.byID[def.ID], repo.byID[private.ID])
	}
}

// Deleting the default would leave tasks with nothing to fall back to.
func TestDeleteRefusesTheDefault(t *testing.T) {
	repo, def, shared, _ := agentFixture()
	svc := NewTutorAgentService(repo)
	err := svc.Delete(context.Background(), def.ID)
	var c *ConflictError
	if !errors.As(err, &c) || !strings.Contains(c.Msg, "default") {
		t.Fatalf("want a conflict about the default, got %v", err)
	}
	if err := svc.Delete(context.Background(), shared.ID); err != nil {
		t.Fatalf("a non-default agent should delete: %v", err)
	}
	if _, ok := repo.byID[shared.ID]; ok {
		t.Fatal("agent still there")
	}
	if _, ok := IsValueError(svc.Delete(context.Background(), uuid.New())); !ok {
		t.Fatal("an unknown agent should be not found")
	}
}

// A duplicate is a new shared agent owned by the admin, never the default.
func TestDuplicateCopiesTheInstructions(t *testing.T) {
	repo, def, _, _ := agentFixture()
	repo.byID[def.ID].Approach = "Ask questions."
	svc := NewTutorAgentService(repo)
	c, err := svc.Duplicate(context.Background(), testAdmin, def.ID)
	if err != nil {
		t.Fatal(err)
	}
	if c.ID == def.ID || c.Name != "Default assistant (copy)" || c.Approach != "Ask questions." ||
		c.IsDefault || !c.IsShared || *c.OwnerID != testAdmin.ID {
		t.Fatalf("copy: %+v", c)
	}
}

// A copy's name stays within the column's 120 characters.
func TestDuplicateNameIsCapped(t *testing.T) {
	repo, _, shared, _ := agentFixture()
	repo.byID[shared.ID].Name = strings.Repeat("x", 120)
	c, err := NewTutorAgentService(repo).Duplicate(context.Background(), testAdmin, shared.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n := len([]rune(c.Name)); n != 120 || !strings.HasSuffix(c.Name, " (copy)") {
		t.Fatalf("name %q has %d characters", c.Name, n)
	}
}

// A task may name a shared agent, or a private one its own teacher owns;
// an admin may name any agent.
func TestCheckUsable(t *testing.T) {
	repo, _, shared, private := agentFixture()
	svc := NewTutorAgentService(repo)
	ctx := context.Background()
	other := &model.User{ID: uuid.New(), Role: model.RoleTeacher}
	cases := []struct {
		user *model.User
		id   uuid.UUID
		ok   bool
	}{
		{testTeacher, shared.ID, true},
		{testTeacher, private.ID, true},
		{other, private.ID, false},
		{testAdmin, private.ID, true},
		{testTeacher, uuid.New(), false},
	}
	for i, c := range cases {
		err := svc.CheckUsable(ctx, c.user, c.id)
		if (err == nil) != c.ok {
			t.Errorf("case %d: err=%v, want ok=%v", i, err, c.ok)
		}
	}
}

// The chat resolves a task's agent, and falls back to the default when the
// task names none or names one that no longer exists.
func TestResolveFallsBackToTheDefault(t *testing.T) {
	repo, def, shared, _ := agentFixture()
	svc := NewTutorAgentService(repo)
	ctx := context.Background()
	gone := uuid.New()
	for _, c := range []struct {
		id   *uuid.UUID
		want uuid.UUID
	}{{&shared.ID, shared.ID}, {nil, def.ID}, {&gone, def.ID}} {
		a, err := svc.Resolve(ctx, c.id)
		if err != nil || a == nil || a.ID != c.want {
			t.Errorf("resolve %v: got %+v, %v", c.id, a, err)
		}
	}
}
