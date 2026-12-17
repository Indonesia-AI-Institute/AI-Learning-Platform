package repository

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// Audit is one settings_audit row: who changed which fields (names only,
// never values; PRD p.31).
type Audit struct {
	Actor   *uuid.UUID
	Area    string
	Subject *string
	Fields  []string
}

// AIJobs is which connection and model each AI job uses, plus the Chat
// model's limits and the literacy gate (the columns one Settings save
// writes).
type AIJobs struct {
	ChatConnectionID  *uuid.UUID
	ChatModel         *string
	ChatTemperature   float64
	ChatMaxTokens     int
	ChatMultimodal    bool
	ICAPConnectionID  *uuid.UUID
	ICAPModel         *string
	EssayConnectionID *uuid.UUID
	EssayModel        *string
	// WebSearch and WebFetch are the Web search and fetch tab (D-035);
	// nil leaves its columns as they are.
	WebSearch *WebSearch
	WebFetch  *WebFetch
}

// WebSearch is Settings' Web search columns, the key sealed.
type WebSearch struct {
	Enabled  bool
	Provider string
	KeyEnc   []byte
	KeyMask  *string
	EngineID *string
	URL      *string
	Results  int
	Safe     bool
	Blocked  []string
}

// WebFetch is Settings' Web fetch columns, the key sealed.
type WebFetch struct {
	Enabled bool
	Mode    string
	Reader  string
	KeyEnc  []byte
	KeyMask *string
	Timeout int
	MaxMB   int
	Robots  bool
	Allowed []string
}

// AISettingsRepository stores Admin Settings for AI (PRD P-1..P-5, D-027).
// Every write that changes settings or a connection writes its audit row
// in the same transaction.
type AISettingsRepository interface {
	Connections(ctx context.Context) ([]model.AIConnection, error)
	Connection(ctx context.Context, id uuid.UUID) (*model.AIConnection, error)
	NameTaken(ctx context.Context, name string, except *uuid.UUID) (bool, error)
	CreateConnection(ctx context.Context, c *model.AIConnection, a Audit) error
	UpdateConnection(ctx context.Context, c *model.AIConnection, a Audit) error
	DeleteConnection(ctx context.Context, id uuid.UUID, a Audit) error
	Settings(ctx context.Context) (*model.SchoolSettings, error)
	SaveSettings(ctx context.Context, jobs AIJobs, prompts []model.AIPrompt, by uuid.UUID, a Audit) error
	LatestPrompt(ctx context.Context, kind string) (*model.AIPrompt, error)
	// AddFirstPrompt inserts version 1 of a kind unless one exists.
	AddFirstPrompt(ctx context.Context, kind, text string) error
	// ImportOnce adds the connection and points every job at it, only when
	// no connection exists yet; it reports whether it did.
	ImportOnce(ctx context.Context, c *model.AIConnection, jobs AIJobs) (bool, error)
}

type aiSettingsRepository struct{ db *gorm.DB }

func NewAISettingsRepository(db *gorm.DB) AISettingsRepository { return &aiSettingsRepository{db: db} }

func writeAudit(tx *gorm.DB, a Audit) error {
	if len(a.Fields) == 0 {
		return nil
	}
	return tx.Exec(`INSERT INTO settings_audit (id, actor_id, area, subject, fields, created_at, updated_at)
		VALUES (?, ?, ?, ?, string_to_array(?, ','), now(), now())`,
		uuid.New(), a.Actor, a.Area, a.Subject, strings.Join(a.Fields, ",")).Error
}

func (r *aiSettingsRepository) Connections(ctx context.Context) ([]model.AIConnection, error) {
	var out []model.AIConnection
	err := r.db.WithContext(ctx).Order("created_at ASC, name ASC").Find(&out).Error
	return out, err
}

func (r *aiSettingsRepository) Connection(ctx context.Context, id uuid.UUID) (*model.AIConnection, error) {
	return findOne[model.AIConnection](r.db.WithContext(ctx).Where("id = ?", id))
}

func (r *aiSettingsRepository) NameTaken(ctx context.Context, name string, except *uuid.UUID) (bool, error) {
	q := r.db.WithContext(ctx).Model(&model.AIConnection{}).Where("lower(name) = lower(?)", name)
	if except != nil {
		q = q.Where("id <> ?", *except)
	}
	var n int64
	err := q.Count(&n).Error
	return n > 0, err
}

func (r *aiSettingsRepository) CreateConnection(ctx context.Context, c *model.AIConnection, a Audit) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(c).Error; err != nil {
			return err
		}
		return writeAudit(tx, a)
	})
}

func (r *aiSettingsRepository) UpdateConnection(ctx context.Context, c *model.AIConnection, a Audit) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Save(c).Error; err != nil {
			return err
		}
		return writeAudit(tx, a)
	})
}

func (r *aiSettingsRepository) DeleteConnection(ctx context.Context, id uuid.UUID, a Audit) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Where("id = ?", id).Delete(&model.AIConnection{}).Error; err != nil {
			return err
		}
		return writeAudit(tx, a)
	})
}

func (r *aiSettingsRepository) Settings(ctx context.Context) (*model.SchoolSettings, error) {
	s, err := findOne[model.SchoolSettings](r.db.WithContext(ctx).Where("id = 1"))
	if err != nil || s != nil {
		return s, err
	}
	// The revision inserts the row; if it is ever missing, the defaults.
	return &model.SchoolSettings{ID: 1, RequireLiteracyTest: true, ChatTemperature: 1, ChatMaxTokens: 1024, ChatMultimodal: true,
		WebSearchProvider: model.SearchTavily, WebSearchResults: 5, WebSearchSafe: true, WebFetchMode: model.FetchDirect,
		WebFetchReader: model.ReaderJina, WebFetchTimeout: 15, WebFetchMaxMB: 2, WebFetchRobots: true}, nil
}

func jobColumns(j AIJobs) map[string]any {
	cols := map[string]any{
		"chat_connection_id": j.ChatConnectionID, "chat_model": j.ChatModel,
		"chat_temperature": j.ChatTemperature, "chat_max_tokens": j.ChatMaxTokens, "chat_multimodal": j.ChatMultimodal,
		"icap_connection_id": j.ICAPConnectionID, "icap_model": j.ICAPModel,
		"essay_connection_id": j.EssayConnectionID, "essay_model": j.EssayModel,
	}
	if w := j.WebSearch; w != nil {
		for k, v := range map[string]any{
			"web_search_enabled": w.Enabled, "web_search_provider": w.Provider, "web_search_key_enc": w.KeyEnc,
			"web_search_key_mask": w.KeyMask, "web_search_engine_id": w.EngineID, "web_search_url": w.URL,
			"web_search_results": w.Results, "web_search_safe": w.Safe, "web_search_blocked": model.TextArray(orEmpty(w.Blocked)),
		} {
			cols[k] = v
		}
	}
	if w := j.WebFetch; w != nil {
		for k, v := range map[string]any{
			"web_fetch_enabled": w.Enabled, "web_fetch_mode": w.Mode, "web_fetch_reader": w.Reader, "web_fetch_key_enc": w.KeyEnc,
			"web_fetch_key_mask": w.KeyMask, "web_fetch_timeout": w.Timeout, "web_fetch_max_mb": w.MaxMB,
			"web_fetch_robots": w.Robots, "web_fetch_allowed": model.TextArray(orEmpty(w.Allowed)),
		} {
			cols[k] = v
		}
	}
	return cols
}

func orEmpty(a []string) []string {
	if a == nil {
		return []string{}
	}
	return a
}

func (r *aiSettingsRepository) SaveSettings(ctx context.Context, jobs AIJobs, prompts []model.AIPrompt, by uuid.UUID, a Audit) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		cols := jobColumns(jobs)
		cols["updated_by"], cols["updated_at"] = by, time.Now().UTC()
		if err := tx.Model(&model.SchoolSettings{}).Where("id = 1").Updates(cols).Error; err != nil {
			return err
		}
		for i := range prompts {
			p := &prompts[i]
			// The next version is read inside the transaction; two saves at
			// once meet the unique (kind, version) and one fails.
			var latest int
			if err := tx.Model(&model.AIPrompt{}).Where("kind = ?", p.Kind).Select("COALESCE(max(version), 0)").Scan(&latest).Error; err != nil {
				return err
			}
			p.ID, p.Version, p.CreatedBy = uuid.New(), latest+1, &by
			if err := tx.Create(p).Error; err != nil {
				return err
			}
		}
		return writeAudit(tx, a)
	})
}

func (r *aiSettingsRepository) LatestPrompt(ctx context.Context, kind string) (*model.AIPrompt, error) {
	return findOne[model.AIPrompt](r.db.WithContext(ctx).Where("kind = ?", kind).Order("version DESC"))
}

func (r *aiSettingsRepository) AddFirstPrompt(ctx context.Context, kind, text string) error {
	return r.db.WithContext(ctx).Exec(`INSERT INTO ai_prompts (id, kind, version, text, created_at, updated_at)
		SELECT ?, ?, 1, ?, now(), now()
		WHERE NOT EXISTS (SELECT 1 FROM ai_prompts WHERE kind = ?)
		ON CONFLICT (kind, version) DO NOTHING`, uuid.New(), kind, text, kind).Error
}

// importLock keeps two API processes starting at once from importing the
// .env.be provider twice.
const importLock = 727001

func (r *aiSettingsRepository) ImportOnce(ctx context.Context, c *model.AIConnection, jobs AIJobs) (bool, error) {
	done := false
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Exec("SELECT pg_advisory_xact_lock(?)", importLock).Error; err != nil {
			return err
		}
		var n int64
		if err := tx.Model(&model.AIConnection{}).Count(&n).Error; err != nil || n > 0 {
			return err
		}
		if err := tx.Create(c).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.SchoolSettings{}).Where("id = 1").Updates(map[string]any{
			"chat_connection_id": jobs.ChatConnectionID, "chat_model": jobs.ChatModel,
			"chat_temperature": jobs.ChatTemperature, "chat_max_tokens": jobs.ChatMaxTokens, "chat_multimodal": jobs.ChatMultimodal,
			"icap_connection_id": jobs.ICAPConnectionID, "icap_model": jobs.ICAPModel,
			"essay_connection_id": jobs.EssayConnectionID, "essay_model": jobs.EssayModel,
		}).Error; err != nil {
			return err
		}
		done = true
		return writeAudit(tx, Audit{Area: model.AuditConnection, Subject: &c.Name, Fields: []string{"imported from .env.be"}})
	})
	return done, err
}
