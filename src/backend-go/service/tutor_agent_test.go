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
		case "web_search":
			a.WebSearch = v.(bool)
		case "web_fetch":
			a.WebFetch = v.(bool)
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

func (m *memAgents) ScopeNames(_ context.Context, shared bool, owner, except uuid.UUID) (map[string]bool, error) {
	out := map[string]bool{}
	for _, a := range m.byID {
		if a.ID == except || a.IsShared != shared {
			continue
		}
		if !shared && (a.OwnerID == nil || *a.OwnerID != owner) {
			continue
		}
		out[model.AgentNameKey(a.Name)] = true
	}
	return out, nil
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

// agentRole picks one of agentFixture's agents, or an unknown id.
type agentRole int

const (
	agentDefault agentRole = iota
	agentShared
	agentPrivate
	agentUnknown
)

func pickAgent(r agentRole, def, shared, private *model.TutorAgent) uuid.UUID {
	switch r {
	case agentDefault:
		return def.ID
	case agentShared:
		return shared.ID
	case agentPrivate:
		return private.ID
	}
	return uuid.New()
}

// An agent an admin creates belongs to them and is shared with every
// teacher, never the default.
func TestCreateAgentIsSharedAndOwned(t *testing.T) {
	cases := []struct {
		name string
		in   AgentInput
	}{
		{"persona only", AgentInput{Name: "Writing coach", Persona: "You coach."}},
		{"every section", AgentInput{Name: "Lab coach", Persona: "You coach.", Approach: "Ask.", Guardrails: "No answers.", ResponseStyle: "Short."}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, _, _, _ := agentFixture()
			a, err := NewTutorAgentService(repo).Create(context.Background(), testAdmin, c.in)
			if err != nil {
				t.Fatal(err)
			}
			if !a.IsShared || a.IsDefault || a.OwnerID == nil || *a.OwnerID != testAdmin.ID || a.Number == 0 || a.Name != c.in.Name {
				t.Fatalf("created: %+v", a)
			}
		})
	}
}

// Making an agent the default moves the default and shares the agent: a
// private agent becomes shared this way.
func TestMakeDefaultMovesTheDefaultAndShares(t *testing.T) {
	cases := []struct {
		name  string
		agent agentRole
	}{
		{"private agent", agentPrivate},
		{"shared agent", agentShared},
		{"already the default", agentDefault},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, def, shared, private := agentFixture()
			id := pickAgent(c.agent, def, shared, private)
			if err := NewTutorAgentService(repo).MakeDefault(context.Background(), id); err != nil {
				t.Fatal(err)
			}
			defaults := 0
			for _, a := range repo.byID {
				if a.IsDefault {
					defaults++
				}
			}
			if defaults != 1 || !repo.byID[id].IsDefault || !repo.byID[id].IsShared {
				t.Fatalf("%d defaults; agent %+v", defaults, repo.byID[id])
			}
		})
	}
}

// Deleting the default would leave tasks with nothing to fall back to.
func TestDeleteAgent(t *testing.T) {
	cases := []struct {
		name  string
		agent agentRole
		check func(error) bool
	}{
		{"the default is refused", agentDefault, func(err error) bool {
			var c *ConflictError
			return errors.As(err, &c) && strings.Contains(c.Msg, "default")
		}},
		{"a shared agent", agentShared, noErr},
		{"a private agent", agentPrivate, noErr},
		{"unknown agent", agentUnknown, func(err error) bool { _, ok := IsValueError(err); return ok }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, def, shared, private := agentFixture()
			id := pickAgent(c.agent, def, shared, private)
			err := NewTutorAgentService(repo).Delete(context.Background(), id)
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
			if _, kept := repo.byID[id]; kept != (err != nil && c.agent != agentUnknown) {
				t.Fatalf("agent kept = %v after err %v", kept, err)
			}
		})
	}
}

// A duplicate is a new shared agent owned by the admin, never the
// default, with the instructions copied and a name within 120 characters.
func TestDuplicateAgent(t *testing.T) {
	cases := []struct {
		name     string
		agent    agentRole
		srcName  string
		wantName string
	}{
		{"the default", agentDefault, "Default assistant", "Default assistant (copy)"},
		{"a private agent", agentPrivate, "English buddy", "English buddy (copy)"},
		{"a 120-character name is cut", agentShared, strings.Repeat("x", 120), strings.Repeat("x", 113) + " (copy)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, def, shared, private := agentFixture()
			id := pickAgent(c.agent, def, shared, private)
			repo.byID[id].Name, repo.byID[id].Approach = c.srcName, "Ask questions."
			cp, err := NewTutorAgentService(repo).Duplicate(context.Background(), testAdmin, id)
			if err != nil {
				t.Fatal(err)
			}
			if cp.ID == id || cp.Name != c.wantName || len([]rune(cp.Name)) > 120 || cp.Approach != "Ask questions." ||
				cp.IsDefault || !cp.IsShared || *cp.OwnerID != testAdmin.ID {
				t.Fatalf("copy: %+v", cp)
			}
		})
	}
}

// PRD p.8 (D-043 Q-f): a task's agent is Shared or one of the class
// owner's Private agents, whoever edits the task (an admin too).
func TestCheckUsableByClassOwner(t *testing.T) {
	other := uuid.New()
	cases := []struct {
		name  string
		owner uuid.UUID
		agent agentRole
		ok    bool
	}{
		{"shared agent", testTeacher.ID, agentShared, true},
		{"the class owner's private agent", testTeacher.ID, agentPrivate, true},
		{"another teacher's private agent (an admin editing too)", other, agentPrivate, false},
		{"unknown agent", testTeacher.ID, agentUnknown, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, def, shared, private := agentFixture()
			err := NewTutorAgentService(repo).CheckUsable(context.Background(), c.owner, pickAgent(c.agent, def, shared, private))
			if (err == nil) != c.ok {
				t.Fatalf("err=%v, want ok=%v", err, c.ok)
			}
		})
	}
}

// PRD p.8 (AGENT-FIELDS, D-043 Q-e): a name is unique within its
// visibility, case and spaces ignored; a copy picks " (2)".
func TestAgentNameUnique(t *testing.T) {
	other := &model.User{ID: uuid.New(), Role: model.RoleTeacher, Status: model.StatusActive}
	type call func(*TutorAgentService) (*model.TutorAgent, error)
	in := func(name string) AgentInput { return AgentInput{Name: name, Persona: "p"} }
	cases := []struct {
		name     string
		call     call
		wantErr  string
		wantName string
	}{
		{"shared clash, other case and spaces", func(s *TutorAgentService) (*model.TutorAgent, error) {
			return s.Create(context.Background(), testAdmin, in("  socratic TUTOR "))
		}, msgSharedNameTaken, ""},
		{"private clash, same owner", func(s *TutorAgentService) (*model.TutorAgent, error) {
			return s.CreateMine(context.Background(), testTeacher, in("english buddy"))
		}, msgPrivateNameTaken, ""},
		{"same private name, other owner", func(s *TutorAgentService) (*model.TutorAgent, error) {
			return s.CreateMine(context.Background(), other, in("English buddy"))
		}, "", "English buddy"},
		{"private name equal to a shared one", func(s *TutorAgentService) (*model.TutorAgent, error) {
			return s.CreateMine(context.Background(), testTeacher, in("Socratic tutor"))
		}, "", "Socratic tutor"},
		{"rename onto another shared name", func(s *TutorAgentService) (*model.TutorAgent, error) {
			repo := s.agents.(*memAgents)
			for _, a := range repo.byID {
				if a.Name == "Socratic tutor" {
					return s.Update(context.Background(), a.ID, in("Default Assistant"))
				}
			}
			return nil, nil
		}, msgSharedNameTaken, ""},
		{"keep own name on edit", func(s *TutorAgentService) (*model.TutorAgent, error) {
			repo := s.agents.(*memAgents)
			for _, a := range repo.byID {
				if a.Name == "Socratic tutor" {
					return s.Update(context.Background(), a.ID, in("Socratic Tutor"))
				}
			}
			return nil, nil
		}, "", "Socratic Tutor"},
		{"duplicate twice gets (2)", func(s *TutorAgentService) (*model.TutorAgent, error) {
			repo := s.agents.(*memAgents)
			var id uuid.UUID
			for _, a := range repo.byID {
				if a.Name == "Socratic tutor" {
					id = a.ID
				}
			}
			if _, err := s.Duplicate(context.Background(), testAdmin, id); err != nil {
				return nil, err
			}
			return s.Duplicate(context.Background(), testAdmin, id)
		}, "", "Socratic tutor (copy) (2)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, _, _, _ := agentFixture()
			a, err := c.call(NewTutorAgentService(repo))
			if c.wantErr != "" {
				if msg := conflict(t, err); msg != c.wantErr {
					t.Fatalf("message %q, want %q", msg, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if a.Name != c.wantName {
				t.Fatalf("name %q, want %q", a.Name, c.wantName)
			}
		})
	}
}

// The chat resolves a task's agent, and falls back to the default when the
// task names none or names one that no longer exists.
func TestResolveFallsBackToTheDefault(t *testing.T) {
	cases := []struct {
		name  string
		agent *agentRole // nil: the task names none
		want  agentRole
	}{
		{"named agent", func() *agentRole { r := agentShared; return &r }(), agentShared},
		{"none named", nil, agentDefault},
		{"agent gone", func() *agentRole { r := agentUnknown; return &r }(), agentDefault},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, def, shared, private := agentFixture()
			var id *uuid.UUID
			if c.agent != nil {
				v := pickAgent(*c.agent, def, shared, private)
				id = &v
			}
			a, err := NewTutorAgentService(repo).Resolve(context.Background(), id)
			if err != nil || a == nil || a.ID != pickAgent(c.want, def, shared, private) {
				t.Fatalf("got %+v, %v", a, err)
			}
		})
	}
}

// An agent's web switches (AGENT-FIELDS, D-035): off unless set, kept by
// an edit that leaves them out, copied by Duplicate.
func TestAgentWebSwitches(t *testing.T) {
	on, off := true, false
	type step struct {
		op           string // create, update, duplicate
		search, fetc *bool
		want         [2]bool
	}
	cases := []struct {
		name  string
		steps []step
	}{
		{"created off by default", []step{{op: "create", want: [2]bool{false, false}}}},
		{"created on", []step{{op: "create", search: &on, fetc: &on, want: [2]bool{true, true}}}},
		{"edit without them keeps them", []step{
			{op: "create", search: &on, want: [2]bool{true, false}},
			{op: "update", want: [2]bool{true, false}},
		}},
		{"edit turns one off and one on", []step{
			{op: "create", search: &on, want: [2]bool{true, false}},
			{op: "update", search: &off, fetc: &on, want: [2]bool{false, true}},
		}},
		{"duplicate copies them", []step{
			{op: "create", search: &on, fetc: &on, want: [2]bool{true, true}},
			{op: "duplicate", want: [2]bool{true, true}},
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, _, _, _ := agentFixture()
			svc := NewTutorAgentService(repo)
			ctx := context.Background()
			var a *model.TutorAgent
			for i, s := range c.steps {
				in := AgentInput{Name: "Lab coach", Persona: "You coach.", WebSearch: s.search, WebFetch: s.fetc}
				var err error
				switch s.op {
				case "create":
					a, err = svc.Create(ctx, testAdmin, in)
				case "update":
					a, err = svc.Update(ctx, a.ID, in)
				case "duplicate":
					a, err = svc.Duplicate(ctx, testAdmin, a.ID)
				}
				if err != nil {
					t.Fatalf("step %d: %v", i, err)
				}
				if got := [2]bool{a.WebSearch, a.WebFetch}; got != s.want {
					t.Fatalf("step %d: switches %v, want %v", i, got, s.want)
				}
			}
		})
	}
}
