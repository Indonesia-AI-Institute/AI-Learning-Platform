package repository

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	_ "github.com/jackc/pgx/v5/stdlib"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// The insert is ON CONFLICT (event_id) DO NOTHING, so a retried task
// counts once (D-040 Q-3), and leaves inserted_at to the database. A dry
// run shows the statement without a database.
func TestAnalyticsEventInsertSQL(t *testing.T) {
	// sql.Open connects only on first use, which a dry run never makes.
	conn, err := sql.Open("pgx", "host=127.0.0.1 port=1 dbname=none")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	db, err := gorm.Open(postgres.New(postgres.Config{Conn: conn}),
		&gorm.Config{DryRun: true, DisableAutomaticPing: true, SkipDefaultTransaction: true})
	if err != nil {
		t.Fatal(err)
	}
	var stmt string
	if err := db.Callback().Create().After("gorm:create").Register("capture", func(tx *gorm.DB) {
		stmt = tx.Statement.SQL.String()
	}); err != nil {
		t.Fatal(err)
	}
	e := &model.AnalyticsEvent{EventID: uuid.New(), Name: "user_logged_in", OccurredAt: time.Now(), Source: "api",
		Properties: model.JSONObject{"role": "student"}}
	if err := NewAnalyticsEventRepository(db).Insert(context.Background(), e); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		ok   bool
	}{
		{"inserts into analytics_events", strings.HasPrefix(stmt, `INSERT INTO "analytics_events"`)},
		{"ignores a known event_id", strings.HasSuffix(stmt, `ON CONFLICT ("event_id") DO NOTHING`)},
		{"leaves inserted_at to the database", !strings.Contains(stmt, "inserted_at")},
	} {
		t.Run(c.name, func(t *testing.T) {
			if !c.ok {
				t.Fatalf("SQL: %s", stmt)
			}
		})
	}
}
