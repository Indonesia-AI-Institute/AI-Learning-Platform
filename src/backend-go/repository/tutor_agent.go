package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// ErrDefaultAgent is a write that would leave the platform without a default
// tutor agent.
var ErrDefaultAgent = errors.New("the default tutor agent cannot be deleted")

// AgentRow is an agent as the admin screen lists it: with its owner and how
// many tasks use it.
type AgentRow struct {
	model.TutorAgent
	OwnerName *string
	OwnerRole *model.UserRole
	TaskCount int64
}

type TutorAgentRepository interface {
	// List is every agent, default first, then newest first.
	List(ctx context.Context) ([]AgentRow, error)
	// ListUsable is what a user may attach to a task: shared agents and
	// their own.
	ListUsable(ctx context.Context, userID uuid.UUID) ([]AgentRow, error)
	Get(ctx context.Context, id uuid.UUID) (*model.TutorAgent, error)
	// Default is the default agent, or nil if there is none.
	Default(ctx context.Context) (*model.TutorAgent, error)
	Create(ctx context.Context, a *model.TutorAgent) error
	Update(ctx context.Context, id uuid.UUID, fields map[string]any) error
	// MakeDefault moves the default to id and shares it, in one transaction.
	// Tasks that followed the old default are pinned to it.
	MakeDefault(ctx context.Context, id uuid.UUID) error
	// Delete removes a non-default agent that no task uses (PRD: deleting
	// is blocked while any task uses the agent). ErrDefaultAgent for the
	// default, *AgentInUseError while tasks use it.
	Delete(ctx context.Context, id uuid.UUID) error
	// ScopeNames are the names (as model.AgentNameKey) of the agents in one
	// visibility (PRD p.8): the Shared ones, or ownerID's Private ones;
	// except (uuid.Nil for none) is left out.
	ScopeNames(ctx context.Context, shared bool, ownerID, except uuid.UUID) (map[string]bool, error)
}

type tutorAgentRepository struct{ db *gorm.DB }

func NewTutorAgentRepository(db *gorm.DB) TutorAgentRepository { return &tutorAgentRepository{db: db} }

// rows selects agents with owner and task count.
func (r *tutorAgentRepository) rows(ctx context.Context, where string, args ...any) ([]AgentRow, error) {
	var out []AgentRow
	q := r.db.WithContext(ctx).Table("tutor_agents AS a").
		Select(`a.*, u.full_name AS owner_name, u.role AS owner_role,
			(SELECT count(*) FROM tasks t WHERE t.agent_id = a.id) AS task_count`).
		Joins("LEFT JOIN users u ON u.id = a.owner_id")
	if where != "" {
		q = q.Where(where, args...)
	}
	err := q.Order("a.is_default DESC, a.number DESC").Scan(&out).Error
	return out, err
}

func (r *tutorAgentRepository) List(ctx context.Context) ([]AgentRow, error) {
	return r.rows(ctx, "")
}

func (r *tutorAgentRepository) ListUsable(ctx context.Context, userID uuid.UUID) ([]AgentRow, error) {
	return r.rows(ctx, "a.is_shared OR a.owner_id = ?", userID)
}

func (r *tutorAgentRepository) Get(ctx context.Context, id uuid.UUID) (*model.TutorAgent, error) {
	return findOne[model.TutorAgent](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *tutorAgentRepository) Default(ctx context.Context) (*model.TutorAgent, error) {
	return findOne[model.TutorAgent](r.db.WithContext(ctx).Where("is_default"))
}

func (r *tutorAgentRepository) Create(ctx context.Context, a *model.TutorAgent) error {
	return r.db.WithContext(ctx).Create(a).Error
}

func (r *tutorAgentRepository) Update(ctx context.Context, id uuid.UUID, fields map[string]any) error {
	return r.db.WithContext(ctx).Model(&model.TutorAgent{}).Where("id = ?", id).Updates(fields).Error
}

func (r *tutorAgentRepository) MakeDefault(ctx context.Context, id uuid.UUID) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// Tasks that name no agent follow the default. Pin them to the
		// outgoing one first: existing tasks keep the agent they use, and
		// only new tasks start with the new default.
		if err := tx.Exec(`UPDATE tasks SET agent_id = (SELECT id FROM tutor_agents WHERE is_default), updated_at = ?
			WHERE agent_id IS NULL AND EXISTS (SELECT 1 FROM tutor_agents WHERE is_default AND id <> ?)`,
			utils.Now(), id).Error; err != nil {
			return err
		}
		// Cleared next: the partial unique index allows one default at a
		// time, and Postgres checks it per statement.
		if err := tx.Model(&model.TutorAgent{}).Where("is_default AND id <> ?", id).
			Updates(map[string]any{"is_default": false, "updated_at": utils.Now()}).Error; err != nil {
			return err
		}
		res := tx.Model(&model.TutorAgent{}).Where("id = ?", id).
			Updates(map[string]any{"is_default": true, "is_shared": true, "updated_at": utils.Now()})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return nil
	})
}

func (r *tutorAgentRepository) Delete(ctx context.Context, id uuid.UUID) error {
	// The condition is part of the DELETE, so a concurrent make-default
	// cannot slip the default out from under the check.
	var used int64
	if err := r.db.WithContext(ctx).Model(&model.Task{}).Where("agent_id = ?", id).Count(&used).Error; err != nil {
		return err
	}
	if used > 0 {
		return &AgentInUseError{N: used}
	}
	res := r.db.WithContext(ctx).Where("id = ? AND NOT is_default", id).Delete(&model.TutorAgent{})
	if errors.Is(res.Error, gorm.ErrForeignKeyViolated) {
		// A task took the agent between the count and the delete; the
		// foreign key (ON DELETE RESTRICT) refused it.
		return &AgentInUseError{N: 1}
	}
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		a, err := r.Get(ctx, id)
		if err != nil {
			return err
		}
		if a != nil && a.IsDefault {
			return ErrDefaultAgent
		}
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (r *tutorAgentRepository) ScopeNames(ctx context.Context, shared bool, ownerID, except uuid.UUID) (map[string]bool, error) {
	return agentScopeNames(r.db.WithContext(ctx), shared, ownerID, except)
}

func agentScopeNames(db *gorm.DB, shared bool, ownerID, except uuid.UUID) (map[string]bool, error) {
	q := db.Model(&model.TutorAgent{}).Where("id <> ?", except)
	if shared {
		q = q.Where("is_shared")
	} else {
		q = q.Where("NOT is_shared AND owner_id = ?", ownerID)
	}
	var names []string
	if err := q.Pluck("name", &names).Error; err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(names))
	for _, n := range names {
		out[model.AgentNameKey(n)] = true
	}
	return out, nil
}

// copyAgentsForOwner gives owner a Private copy of every agent the class's
// tasks use that is neither Shared nor already owner's, once each, named
// to be unique among owner's agents, and points the tasks at the copies
// (PRD p.8: a task's agent is Shared or one of the class owner's; WP-17,
// D-043 Q-f, as D-018 Q-2 does for a class copy). Run in the transaction
// that moves the class.
func copyAgentsForOwner(tx *gorm.DB, classID, owner uuid.UUID) error {
	var agents []model.TutorAgent
	if err := tx.Where(`id IN (SELECT agent_id FROM tasks WHERE class_id = ?) AND NOT is_shared
		AND (owner_id IS NULL OR owner_id <> ?)`, classID, owner).Order("number").Find(&agents).Error; err != nil {
		return err
	}
	if len(agents) == 0 {
		return nil
	}
	taken, err := agentScopeNames(tx, false, owner, uuid.Nil)
	if err != nil {
		return err
	}
	now := utils.Now()
	for _, a := range agents {
		name := model.UniqueAgentName(a.Name, taken)
		taken[model.AgentNameKey(name)] = true
		cp := model.TutorAgent{
			ID: uuid.New(), Name: name, Description: a.Description, Persona: a.Persona, Approach: a.Approach,
			Guardrails: a.Guardrails, ResponseStyle: a.ResponseStyle, OwnerID: &owner,
			WebSearch: a.WebSearch, WebFetch: a.WebFetch, CreatedAt: now, UpdatedAt: now,
		}
		if err := tx.Create(&cp).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.Task{}).Where("class_id = ? AND agent_id = ?", classID, a.ID).
			Updates(map[string]any{"agent_id": cp.ID, "updated_at": now}).Error; err != nil {
			return err
		}
	}
	return nil
}

// AgentInUseError is a delete refused because N tasks still use the agent.
type AgentInUseError struct{ N int64 }

func (e *AgentInUseError) Error() string { return "agent is used by tasks" }
