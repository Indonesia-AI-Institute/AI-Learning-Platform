package repository

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// MaterialRow is a class material as the Materials tab lists it, without
// its bytes, with the name of whoever added it.
type MaterialRow struct {
	ID           uuid.UUID
	ClassID      uuid.UUID
	FileName     string
	FileType     string
	SizeBytes    int64
	UploadedBy   *uuid.UUID
	UploaderName *string
	CreatedAt    time.Time
}

// ErrClassFull is an upload refused because the class's files would pass
// the per-class limit.
var ErrClassFull = errors.New("class storage limit reached")

type MaterialRepository interface {
	List(ctx context.Context, classID uuid.UUID) ([]MaterialRow, error)
	Row(ctx context.Context, id uuid.UUID) (*MaterialRow, error)
	// File loads the full row, with its object key.
	File(ctx context.Context, id uuid.UUID) (*model.ClassMaterial, error)
	// ObjectKeys are the storage keys of every file of a class.
	ObjectKeys(ctx context.Context, classID uuid.UUID) ([]string, error)
	// Create stores the file under a name unique in its class (a clash
	// gets a numbered suffix), refusing with ErrClassFull when the class
	// would hold more than limit bytes, or ErrNotFound when the class is
	// gone. One transaction holding the class row, so two uploads cannot
	// both pass the limit or take the same name.
	Create(ctx context.Context, m *model.ClassMaterial, limit int64) error
	Delete(ctx context.Context, id uuid.UUID) (bool, error)
}

type materialRepository struct{ db *gorm.DB }

func NewMaterialRepository(db *gorm.DB) MaterialRepository { return &materialRepository{db: db} }

func (r *materialRepository) rows(ctx context.Context) *gorm.DB {
	return r.db.WithContext(ctx).Table("class_materials AS m").
		Select(`m.id, m.class_id, m.file_name, m.file_type, m.size_bytes,
			m.uploaded_by, u.full_name AS uploader_name, m.created_at`).
		Joins("LEFT JOIN users u ON u.id = m.uploaded_by")
}

func (r *materialRepository) List(ctx context.Context, classID uuid.UUID) ([]MaterialRow, error) {
	var out []MaterialRow
	err := r.rows(ctx).Where("m.class_id = ?", classID).Order("m.created_at DESC, m.id").Scan(&out).Error
	return out, err
}

func (r *materialRepository) Row(ctx context.Context, id uuid.UUID) (*MaterialRow, error) {
	var out []MaterialRow
	if err := r.rows(ctx).Where("m.id = ?", id).Scan(&out).Error; err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	return &out[0], nil
}

func (r *materialRepository) File(ctx context.Context, id uuid.UUID) (*model.ClassMaterial, error) {
	return findOne[model.ClassMaterial](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *materialRepository) ObjectKeys(ctx context.Context, classID uuid.UUID) ([]string, error) {
	var keys []string
	err := r.db.WithContext(ctx).Model(&model.ClassMaterial{}).Where("class_id = ?", classID).Pluck("object_key", &keys).Error
	return keys, err
}

func (r *materialRepository) Create(ctx context.Context, m *model.ClassMaterial, limit int64) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := lockClass(tx, m.ClassID); err != nil {
			return err
		}
		var used int64
		if err := tx.Model(&model.ClassMaterial{}).Where("class_id = ?", m.ClassID).
			Select("COALESCE(sum(size_bytes), 0)").Scan(&used).Error; err != nil {
			return err
		}
		if used+m.SizeBytes > limit {
			return ErrClassFull
		}
		var names []string
		if err := tx.Model(&model.ClassMaterial{}).Where("class_id = ?", m.ClassID).Pluck("file_name", &names).Error; err != nil {
			return err
		}
		taken := make(map[string]bool, len(names))
		for _, n := range names {
			taken[n] = true
		}
		m.FileName = UniqueFileName(m.FileName, taken)
		return tx.Create(m).Error
	})
}

func (r *materialRepository) Delete(ctx context.Context, id uuid.UUID) (bool, error) {
	res := r.db.WithContext(ctx).Where("id = ?", id).Delete(&model.ClassMaterial{})
	return res.RowsAffected > 0, res.Error
}

// lockClass takes the class row FOR UPDATE; ErrNotFound if it is gone.
func lockClass(tx *gorm.DB, classID uuid.UUID) error {
	var n int64
	res := tx.Raw("SELECT 1 FROM classes WHERE id = ? FOR UPDATE", classID).Scan(&n)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return ErrNotFound
	}
	return nil
}

// UniqueFileName is name, or when it is taken "name (2).ext", "name (3).ext"
// and so on (PRD: duplicates in one class get a numbered suffix). The
// migration that moved course files to classes uses the same shape.
func UniqueFileName(name string, taken map[string]bool) string {
	if !taken[name] {
		return name
	}
	ext := filepath.Ext(name)
	if ext == name || strings.ContainsAny(ext, "/ ") {
		ext = ""
	}
	base := strings.TrimSuffix(name, ext)
	for i := 2; ; i++ {
		candidate := base + " (" + strconv.Itoa(i) + ")" + ext
		if !taken[candidate] {
			return candidate
		}
	}
}
