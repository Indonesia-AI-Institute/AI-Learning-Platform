package repository

import (
	"context"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// AnalyticsEventRepository writes analytics events (WP-11, D-040).
type AnalyticsEventRepository interface {
	// Insert stores e once: an event_id already stored is left as it is,
	// so a retried task never counts twice.
	Insert(ctx context.Context, e *model.AnalyticsEvent) error
}

type analyticsEventRepository struct{ db *gorm.DB }

func NewAnalyticsEventRepository(db *gorm.DB) AnalyticsEventRepository {
	return &analyticsEventRepository{db: db}
}

func (r *analyticsEventRepository) Insert(ctx context.Context, e *model.AnalyticsEvent) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "event_id"}}, DoNothing: true,
	}).Create(e).Error
}
