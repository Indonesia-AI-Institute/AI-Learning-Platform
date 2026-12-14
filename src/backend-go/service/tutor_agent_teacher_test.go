package service

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func permissionIs(msg string) func(error) bool {
	return func(err error) bool { e, ok := IsPermissionError(err); return ok && e.Msg == msg }
}

// PRD T-15 and p.8, D-025: a teacher creates Private agents only, and
// edits or deletes only their own. Another teacher's agent is "not found"
// (its existence is not revealed); a Shared one is refused by name.
func TestTeacherAgentWrites(t *testing.T) {
	other := &model.User{ID: uuid.New(), Role: model.RoleTeacher, Status: model.StatusActive}
	in := AgentInput{Name: "Lab buddy", Persona: "You help with labs."}
	type op int
	const (
		update op = iota
		del
	)
	cases := []struct {
		name  string
		user  *model.User
		op    op
		agent agentRole
		check func(error) bool
	}{
		{"edit own private", testTeacher, update, agentPrivate, noErr},
		{"delete own private", testTeacher, del, agentPrivate, noErr},
		{"edit another teacher's private", other, update, agentPrivate, valueIs(msgNoAgent)},
		{"delete another teacher's private", other, del, agentPrivate, valueIs(msgNoAgent)},
		{"edit a shared agent", testTeacher, update, agentShared, permissionIs(msgSharedAgent)},
		{"delete the default (shared)", testTeacher, del, agentDefault, permissionIs(msgSharedAgent)},
		{"edit an unknown agent", testTeacher, update, agentUnknown, valueIs(msgNoAgent)},
		{"an admin uses the admin routes", testAdmin, update, agentPrivate, permissionIs(msgTeachersOnly)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, def, shared, private := agentFixture()
			id := pickAgent(c.agent, def, shared, private)
			before := repo.byID[id]
			var name string
			if before != nil {
				name = before.Name
			}
			svc := NewTutorAgentService(repo)
			var err error
			if c.op == update {
				_, err = svc.UpdateMine(context.Background(), c.user, id, in)
			} else {
				err = svc.DeleteMine(context.Background(), c.user, id)
			}
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
			after, kept := repo.byID[id]
			switch {
			case err != nil && before != nil && (!kept || after.Name != name):
				t.Fatalf("a refused write changed the agent: kept=%v %+v", kept, after)
			case err == nil && c.op == update && after.Name != in.Name:
				t.Fatalf("not updated: %+v", after)
			case err == nil && c.op == del && kept:
				t.Fatal("not deleted")
			}
		})
	}
}

// A teacher's new agent and a teacher's duplicate are Private and theirs
// (D-025 Q-2); a duplicate needs an agent they can see.
func TestTeacherAgentCreateAndDuplicate(t *testing.T) {
	other := &model.User{ID: uuid.New(), Role: model.RoleTeacher, Status: model.StatusActive}
	cases := []struct {
		name     string
		user     *model.User
		agent    *agentRole // nil: create
		wantName string
		check    func(error) bool
	}{
		{"create", testTeacher, nil, "Lab buddy", noErr},
		{"duplicate a shared agent", testTeacher, ptrRole(agentShared), "Socratic tutor (copy)", noErr},
		{"duplicate the default", testTeacher, ptrRole(agentDefault), "Default assistant (copy)", noErr},
		{"duplicate own private", testTeacher, ptrRole(agentPrivate), "English buddy (copy)", noErr},
		{"duplicate another teacher's private", other, ptrRole(agentPrivate), "", valueIs(msgNoAgent)},
		{"duplicate an unknown agent", testTeacher, ptrRole(agentUnknown), "", valueIs(msgNoAgent)},
		{"an admin cannot create here", testAdmin, nil, "", permissionIs(msgTeachersOnly)},
		{"an admin cannot duplicate here", testAdmin, ptrRole(agentShared), "", permissionIs(msgTeachersOnly)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, def, shared, private := agentFixture()
			n := len(repo.byID)
			svc := NewTutorAgentService(repo)
			var a *model.TutorAgent
			var err error
			if c.agent == nil {
				a, err = svc.CreateMine(context.Background(), c.user, AgentInput{Name: "Lab buddy", Persona: "p"})
			} else {
				a, err = svc.DuplicateMine(context.Background(), c.user, pickAgent(*c.agent, def, shared, private))
			}
			if !c.check(err) {
				t.Fatalf("err %v", err)
			}
			if err != nil {
				if len(repo.byID) != n {
					t.Fatal("a refused request created an agent")
				}
				return
			}
			if a.IsShared || a.IsDefault || a.OwnerID == nil || *a.OwnerID != c.user.ID || a.Name != c.wantName {
				t.Fatalf("created: %+v", a)
			}
		})
	}
}

func ptrRole(r agentRole) *agentRole { return &r }
