package repository

import (
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	. "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func TestAISettingsRepository(t *testing.T) {
	conn := func() *model.AIConnection { return &model.AIConnection{ID: u1, Name: "OpenAI"} }
	audit := Audit{Actor: &u2, Area: model.AuditConnection, Subject: ptr("OpenAI"), Fields: []string{"name", "type"}}
	audited := X(`INSERT INTO settings_audit`, 1).With(Any, u2, model.AuditConnection, "OpenAI", "name,type")
	name := func(db *gorm.DB) (any, error) {
		c, err := NewAISettingsRepository(db).Connection(bg, u1)
		if c == nil {
			return nil, err
		}
		return c.Name, err
	}
	settings := func(db *gorm.DB) (any, error) {
		s, err := NewAISettingsRepository(db).Settings(bg)
		if s == nil {
			return nil, err
		}
		return []any{s.ChatMaxTokens, s.WebFetchTimeout}, err
	}
	saveSettings := func(jobs AIJobs, prompts []model.AIPrompt, a Audit) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			err := NewAISettingsRepository(db).SaveSettings(bg, jobs, prompts, u2, a)
			return views(prompts, func(p model.AIPrompt) int { return p.Version }), err
		}
	}
	importOnce := func(db *gorm.DB) (any, error) {
		return NewAISettingsRepository(db).ImportOnce(bg, conn(), AIJobs{ChatConnectionID: &u1})
	}
	lock := X(`SELECT pg_advisory_xact_lock($1)`, 0).With(importLock)
	runRepo(t, []repoCase{
		{"connections", []Step{Q(`FROM "ai_connections" ORDER BY created_at ASC, name ASC`, Row{"id": u1})},
			func(db *gorm.DB) (any, error) {
				l, err := NewAISettingsRepository(db).Connections(bg)
				return len(l), err
			}, 1, nil},
		{"one connection", []Step{Q(`FROM "ai_connections" WHERE id = $1`, Row{"id": u1, "name": "OpenAI"})}, name, "OpenAI", nil},
		{"name taken by another", []Step{N(`lower(name) = lower($1) AND id <> $2`, 1).With("openai", u1)},
			func(db *gorm.DB) (any, error) { return NewAISettingsRepository(db).NameTaken(bg, "openai", &u1) }, true, nil},
		{"name of a new connection", []Step{N(`lower(name) = lower($1)`, 0).With("openai")},
			func(db *gorm.DB) (any, error) { return NewAISettingsRepository(db).NameTaken(bg, "openai", nil) }, false, nil},
		{"create", Committed(X(`INSERT INTO "ai_connections"`, 1), audited),
			func(db *gorm.DB) (any, error) {
				return nil, NewAISettingsRepository(db).CreateConnection(bg, conn(), audit)
			}, nil, nil},
		{"update", Committed(X(`UPDATE "ai_connections" SET`, 1), audited),
			func(db *gorm.DB) (any, error) {
				return nil, NewAISettingsRepository(db).UpdateConnection(bg, conn(), audit)
			}, nil, nil},
		{"delete", Committed(X(`DELETE FROM "ai_connections" WHERE id = $1`, 1), audited),
			func(db *gorm.DB) (any, error) {
				return nil, NewAISettingsRepository(db).DeleteConnection(bg, u1, audit)
			}, nil, nil},
		{"settings", []Step{Q(`FROM "school_settings" WHERE id = 1`, Row{"id": 1, "chat_max_tokens": 2048, "web_fetch_timeout": 20})}, settings, []any{2048, 20}, nil},
		{"settings without a row are the defaults", []Step{Q(`FROM "school_settings"`)}, settings, []any{1024, 15}, nil},
		{"save the AI providers tab with a prompt", Committed(X(`UPDATE "school_settings" SET "chat_connection_id"=$1`, 1),
			Q(`SELECT COALESCE(max(version), 0) FROM "ai_prompts" WHERE kind = $1`, Row{"max": 4}).With(model.PromptICAP), X(`INSERT INTO "ai_prompts"`, 1), audited),
			saveSettings(AIJobs{ChatConnectionID: &u1}, []model.AIPrompt{{Kind: model.PromptICAP, Text: "t"}}, audit), []int{5}, nil},
		{"save the web tab, no field changed, no audit", Committed(X(`"web_fetch_allowed"=… "web_search_blocked"=`, 1)),
			saveSettings(AIJobs{WebSearch: &WebSearch{Blocked: []string{"x.id"}}, WebFetch: &WebFetch{}}, nil, Audit{}), []int{}, nil},
		{"latest prompt", []Step{Q(`FROM "ai_prompts" WHERE kind = $1 ORDER BY version DESC LIMIT $2`, Row{"version": 5}).With(model.PromptICAP, 1)},
			func(db *gorm.DB) (any, error) {
				p, err := NewAISettingsRepository(db).LatestPrompt(bg, model.PromptICAP)
				return p != nil, err
			}, true, nil},
		{"first prompt", []Step{X(`INSERT INTO ai_prompts … WHERE NOT EXISTS … ON CONFLICT (kind, version) DO NOTHING`, 1).With(Any, model.PromptEssay, "t", model.PromptEssay)},
			func(db *gorm.DB) (any, error) {
				return nil, NewAISettingsRepository(db).AddFirstPrompt(bg, model.PromptEssay, "t")
			}, nil, nil},
		{"import the .env.be provider", Committed(lock, N(`FROM "ai_connections"`, 0), X(`INSERT INTO "ai_connections"`, 1), X(`UPDATE "school_settings"`, 1),
			X(`INSERT INTO settings_audit`, 1).With(Any, nil, model.AuditConnection, "OpenAI", "imported from .env.be")), importOnce, true, nil},
		{"import only into an empty table (D-027)", Committed(lock, N(`FROM "ai_connections"`, 1)), importOnce, false, nil},
	})
}

func TestPageNeverSendsNegatives(t *testing.T) {
	for _, c := range []struct {
		name        string
		skip, limit int
		sql         string
		args        []any
	}{
		{"both given", 5, 10, `LIMIT $1 OFFSET $2`, []any{10, 5}},
		{"negative skip", -1, 10, `LIMIT $1`, []any{10}},
		{"negative limit", 0, -1, `LIMIT $1`, []any{0}},
	} {
		t.Run(c.name, func(t *testing.T) {
			var ids []uuid.UUID
			db := Open(t, Q(c.sql).With(c.args...))
			if err := page(db.Table("users").Select("id"), c.skip, c.limit).Scan(&ids).Error; err != nil {
				t.Fatal(err)
			}
		})
	}
}
