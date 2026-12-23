package repository

import (
	"context"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// CopySource is what a class copy reads from its source (PRD p.6
// "Copying a class"): the tasks, the images their instructions use, the
// class's files, and the tutor agents the tasks link. Students, codes,
// chats and ICAP results are never read.
type CopySource struct {
	// Tasks oldest first, so the copy can keep their order.
	Tasks []model.Task
	// Images attached to a task; unattached editor uploads are left out.
	Images    []model.TaskImage
	Materials []model.ClassMaterial
	// Agents the tasks link, by id.
	Agents map[uuid.UUID]model.TutorAgent
	// OwnerNames are the new owner's Private agent names (as
	// model.AgentNameKey), so an agent copy gets a name of its own
	// (D-043 Q-e).
	OwnerNames map[string]bool
}

// ClassCopy is a copy ready to insert: every row has its new id, and its
// objects are already in storage.
type ClassCopy struct {
	Class     *model.Class
	Agents    []model.TutorAgent
	Tasks     []model.Task
	Images    []model.TaskImage
	Materials []model.ClassMaterial
}

type ClassCopyRepository interface {
	// Source reads classID for a copy owned by owner.
	Source(ctx context.Context, classID, owner uuid.UUID) (*CopySource, error)
	// Insert writes the copy in one transaction: all of it or none.
	Insert(ctx context.Context, c *ClassCopy) error
}

type classCopyRepository struct{ db *gorm.DB }

func NewClassCopyRepository(db *gorm.DB) ClassCopyRepository { return &classCopyRepository{db: db} }

func (r *classCopyRepository) Source(ctx context.Context, classID, owner uuid.UUID) (*CopySource, error) {
	db := r.db.WithContext(ctx)
	src := &CopySource{Agents: map[uuid.UUID]model.TutorAgent{}}
	names, err := agentScopeNames(db, false, owner, uuid.Nil)
	if err != nil {
		return nil, err
	}
	src.OwnerNames = names
	if err := db.Where("class_id = ?", classID).Order("created_at, id").Find(&src.Tasks).Error; err != nil {
		return nil, err
	}
	if err := db.Where("class_id = ? AND task_id IS NOT NULL", classID).Order("created_at, id").
		Find(&src.Images).Error; err != nil {
		return nil, err
	}
	if err := db.Where("class_id = ?", classID).Order("created_at, id").Find(&src.Materials).Error; err != nil {
		return nil, err
	}
	ids := make([]uuid.UUID, 0, len(src.Tasks))
	for _, t := range src.Tasks {
		ids = append(ids, t.AgentID)
	}
	if len(ids) > 0 {
		var agents []model.TutorAgent
		if err := db.Where("id IN ?", ids).Find(&agents).Error; err != nil {
			return nil, err
		}
		for _, a := range agents {
			src.Agents[a.ID] = a
		}
	}
	return src, nil
}

func (r *classCopyRepository) Insert(ctx context.Context, c *ClassCopy) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Omit("Owner").Create(c.Class).Error; err != nil {
			return err
		}
		if len(c.Agents) > 0 {
			if err := tx.Create(&c.Agents).Error; err != nil {
				return err
			}
		}
		if len(c.Tasks) > 0 {
			if err := tx.Create(&c.Tasks).Error; err != nil {
				return err
			}
		}
		if len(c.Images) > 0 {
			if err := tx.Create(&c.Images).Error; err != nil {
				return err
			}
		}
		if len(c.Materials) > 0 {
			if err := tx.Create(&c.Materials).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
