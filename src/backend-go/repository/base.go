// Package repository holds the database access for each table. Queries,
// filters and orderings mirror the Python backend's repositories, so both
// backends return rows in the same order from the same data. Where the
// Python query has no ORDER BY, neither does the one here.
package repository

import (
	"context"

	"gorm.io/gorm"
)

// findOne returns the first matching row, or nil when there is none.
func findOne[T any](q *gorm.DB) (*T, error) {
	var out T
	res := q.Limit(1).Find(&out)
	if res.Error != nil {
		return nil, res.Error
	}
	if res.RowsAffected == 0 {
		return nil, nil
	}
	return &out, nil
}

// page applies skip/limit. Postgres rejects negative values, which made the
// Python backend answer 500; here they are treated as 0.
func page(q *gorm.DB, skip, limit int) *gorm.DB {
	if skip < 0 {
		skip = 0
	}
	if limit < 0 {
		limit = 0
	}
	return q.Offset(skip).Limit(limit)
}

// Tx runs fn in one database transaction.
type Tx interface {
	Transaction(ctx context.Context, fn func(tx *gorm.DB) error) error
}
