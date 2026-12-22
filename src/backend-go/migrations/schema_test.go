package migrations_test

import (
	"database/sql"
	"errors"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"gorm.io/gorm/schema"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// The schema rules the Alembic pytest suite checked, ported to the
// migrated schema (WP-15). Tests of data moves from revisions older than
// the baseline, and of downgrades, are not ported: no database can run
// those any more.

// migrated is a fresh database at the newest migration with the seed.
func migrated(t *testing.T) *sql.DB {
	t.Helper()
	db := testDB(t)
	migrate(t, db)
	exec(t, db, seed...)
	return db
}

func TestSchemaRefuses(t *testing.T) {
	conn := func(name string) string {
		return "INSERT INTO ai_connections (id, name, type, base_url) VALUES (gen_random_uuid(), '" +
			name + "', 'openrouter', 'https://openrouter.ai/api/v1')"
	}
	prompt := func(kind, version string) string {
		return "INSERT INTO ai_prompts (id, kind, version, text) VALUES (gen_random_uuid(), '" +
			kind + "', " + version + ", 't')"
	}
	revision := func(level, reason string) string {
		return "INSERT INTO chat_classification_revisions (id, chat_id, level, reason) VALUES " +
			"(gen_random_uuid(), '" + chatID + "', '" + level + "', '" + reason + "')"
	}
	event := func(name, occurred, source string) string {
		return "INSERT INTO analytics_events (event_id, name, occurred_at, source) VALUES " +
			"(gen_random_uuid(), " + name + ", " + occurred + ", " + source + ")"
	}
	attempt := "00000000-0000-4000-8000-000000000061"
	cases := []struct {
		name    string
		setup   []string
		refused string
	}{
		// AI settings (P-1..P-5, D-027)
		{"chat temperature above 1", nil, "UPDATE school_settings SET chat_temperature = 1.5"},
		{"chat temperature below 0", nil, "UPDATE school_settings SET chat_temperature = -0.1"},
		{"chat max tokens below 256", nil, "UPDATE school_settings SET chat_max_tokens = 255"},
		{"chat max tokens above 8192", nil, "UPDATE school_settings SET chat_max_tokens = 8193"},
		{"an unknown connection type", nil, "INSERT INTO ai_connections (id, name, type, base_url) " +
			"VALUES (gen_random_uuid(), 'x', 'azure', 'https://a')"},
		{"an unknown connection status", nil, "INSERT INTO ai_connections (id, name, type, base_url, " +
			"status) VALUES (gen_random_uuid(), 'x', 'openai', 'https://a', 'ok')"},
		{"an unknown prompt kind", nil, prompt("chat", "1")},
		{"prompt version 0", nil, prompt("icap", "0")},
		{"an unknown audit area", nil, "INSERT INTO settings_audit (id, area, fields) " +
			"VALUES (gen_random_uuid(), 'users', '{name}')"},
		{"connection names unique ignoring case", []string{conn("OpenRouter")}, conn("openrouter")},
		{"a connection in use cannot be deleted",
			[]string{conn("Used"), "UPDATE school_settings SET essay_connection_id = " +
				"(SELECT id FROM ai_connections WHERE name = 'Used')"},
			"DELETE FROM ai_connections WHERE name = 'Used'"},
		{"prompt versions unique per kind",
			[]string{prompt("icap", "1"), prompt("essay", "1"), prompt("icap", "2")}, prompt("icap", "2")},
		// ICAP record (WP-6, D-028)
		{"an unknown AI status", nil, "UPDATE chat_sessions SET ai_status = 'done'"},
		{"an AI level in the wrong case", nil, "UPDATE chat_sessions SET ai_level = 'Interactive'"},
		{"an unknown teacher level", nil, "UPDATE chat_sessions SET teacher_level = 'other', " +
			"teacher_reason = 'ten chars at least'"},
		{"a teacher reason under 10", nil, "UPDATE chat_sessions SET teacher_level = 'active', " +
			"teacher_reason = 'too short'"},
		{"a teacher reason over 500", nil, "UPDATE chat_sessions SET teacher_level = 'active', " +
			"teacher_reason = repeat('x', 501)"},
		{"a teacher level without a reason", nil, "UPDATE chat_sessions SET teacher_level = 'active'"},
		{"effective level is generated", nil, "UPDATE chat_sessions SET effective_level = 'active'"},
		{"a revision reason under 10", nil, revision("active", "short")},
		{"an unknown revision level", nil, revision("none", "ten chars at least")},
		// one chat per task (D-024)
		{"a second chat for the same student and task", nil,
			"INSERT INTO chat_sessions (id, student_id, task_id, is_active) VALUES " +
				"(gen_random_uuid(), '" + studentID + "', '" + taskID + "', true)"},
		{"completed_at without completed_by", nil, "UPDATE chat_sessions SET completed_at = now()"},
		{"completed_by without completed_at", nil, "UPDATE chat_sessions SET completed_by = 'STUDENT'"},
		{"an unknown completer", nil,
			"UPDATE chat_sessions SET completed_at = now(), completed_by = 'TEACHER'"},
		// web search and fetch (WP-5b, D-035)
		{"an unknown search provider", nil, "UPDATE school_settings SET web_search_provider = 'bing'"},
		{"search results 0", nil, "UPDATE school_settings SET web_search_results = 0"},
		{"search results 11", nil, "UPDATE school_settings SET web_search_results = 11"},
		{"an unknown fetch mode", nil, "UPDATE school_settings SET web_fetch_mode = 'proxy'"},
		{"an unknown reader", nil, "UPDATE school_settings SET web_fetch_reader = 'scrapy'"},
		{"fetch timeout 0", nil, "UPDATE school_settings SET web_fetch_timeout = 0"},
		{"fetch timeout 31", nil, "UPDATE school_settings SET web_fetch_timeout = 31"},
		{"fetch size 0 MB", nil, "UPDATE school_settings SET web_fetch_max_mb = 0"},
		{"fetch size 6 MB", nil, "UPDATE school_settings SET web_fetch_max_mb = 6"},
		// analytics events (WP-11, D-040)
		{"an event without a name", nil, event("NULL", "now()", "'api'")},
		{"an event without a time", nil, event("'user_logged_in'", "NULL", "'api'")},
		{"an event without a source", nil, event("'user_logged_in'", "now()", "NULL")},
		// school settings, scheduler, literacy
		{"a second school settings row", nil, "INSERT INTO school_settings (id) VALUES (2)"},
		{"an unknown scheduler run status",
			[]string{"INSERT INTO scheduler_runs (id, job_name, started_at, status) VALUES " +
				"(gen_random_uuid(), 'ended_task_check', now(), 'running')"},
			"UPDATE scheduler_runs SET status = 'done'"},
		{"a second literacy attempt (A-9)",
			[]string{"INSERT INTO literacy_attempts (id, student_id) VALUES ('" + attempt + "', '" + studentID + "')"},
			"INSERT INTO literacy_attempts (id, student_id) VALUES (gen_random_uuid(), '" + studentID + "')"},
		{"an unknown grading status",
			[]string{"INSERT INTO literacy_attempts (id, student_id) VALUES ('" + attempt + "', '" + studentID + "')",
				"INSERT INTO literacy_answers (id, attempt_id, position, q_type, q_prompt, q_max_score, " +
					"essay_text, grading_status) VALUES (gen_random_uuid(), '" + attempt + "', 1, 'ESSAY', " +
					"'<p>Why?</p>', 5, 'Because.', 'PENDING')"},
			"UPDATE literacy_answers SET grading_status = 'REVIEWED'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := migrated(t)
			exec(t, db, c.setup...)
			_, err := db.Exec(c.refused)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) {
				t.Fatalf("accepted, or not refused by Postgres: %s: %v", c.refused, err)
			}
			// 23: a constraint; 22: a bad value (an enum, a generated column).
			// Anything else would be a broken statement, not a rule.
			if class := pgErr.Code[:2]; class != "23" && class != "22" && pgErr.Code != "428C9" {
				t.Fatalf("refused for the wrong reason: %s (%s)", pgErr.Message, pgErr.Code)
			}
		})
	}
}

// Booleans read back as Postgres prints them: t and f.
func TestSchemaKeeps(t *testing.T) {
	question := "00000000-0000-4000-8000-000000000071"
	attempt := "00000000-0000-4000-8000-000000000061"
	image := "00000000-0000-4000-8000-000000000081"
	cases := []struct {
		name  string
		steps []string
		query string
		want  string
	}{
		{"settings defaults", nil,
			"SELECT concat_ws(',', chat_connection_id, chat_model, chat_temperature, chat_max_tokens, " +
				"chat_multimodal, require_literacy_test, updated_by) FROM school_settings",
			"1.00,1024,t,t"},
		{"web defaults", nil,
			"SELECT concat_ws(',', web_search_enabled, web_search_provider, web_search_results, " +
				"web_search_safe, web_search_blocked, web_fetch_enabled, web_fetch_mode, web_fetch_reader, " +
				"web_fetch_timeout, web_fetch_max_mb, web_fetch_robots, web_fetch_allowed, " +
				"web_search_key_enc, web_fetch_key_enc) FROM school_settings",
			"f,tavily,5,t,{},f,direct,jina,15,2,t,{}"},
		{"a new agent has the web tools off", nil,
			"SELECT concat_ws(',', web_search, web_fetch) FROM tutor_agents WHERE id = '" + agentID + "'",
			"f,f"},
		{"a new connection is not tested",
			[]string{"INSERT INTO ai_connections (id, name, type, base_url) VALUES (gen_random_uuid(), " +
				"'OpenRouter', 'openrouter', 'https://openrouter.ai/api/v1')"},
			"SELECT status FROM ai_connections", "not_tested"},
		{"a new chat is pending classification", nil,
			"SELECT concat_ws(',', ai_status, ai_level, effective_level, ai_requeues) FROM chat_sessions",
			"pending,0"},
		{"effective level: none", nil, "SELECT effective_level FROM chat_sessions", "<null>"},
		{"effective level: the AI's",
			[]string{"UPDATE chat_sessions SET ai_level = 'active'"},
			"SELECT effective_level FROM chat_sessions", "active"},
		{"effective level: the teacher's over the AI's",
			[]string{"UPDATE chat_sessions SET ai_level = 'active', teacher_level = 'interactive', " +
				"teacher_reason = 'ten chars at least'"},
			"SELECT effective_level FROM chat_sessions", "interactive"},
		{"effective level: the teacher's alone",
			[]string{"UPDATE chat_sessions SET teacher_level = 'passive', teacher_reason = 'ten chars at least'"},
			"SELECT effective_level FROM chat_sessions", "passive"},
		{"a revision stays when the reviser goes",
			[]string{"INSERT INTO chat_classification_revisions (id, chat_id, level, reason, revised_by) " +
				"VALUES (gen_random_uuid(), '" + chatID + "', 'active', 'ten chars at least', '" + adminID + "')",
				"UPDATE chat_sessions SET teacher_level = 'active', teacher_reason = 'ten chars at least', " +
					"revised_by = '" + adminID + "'",
				"DELETE FROM users WHERE id = '" + adminID + "'"},
			"SELECT concat_ws(',', (SELECT count(*) FROM chat_classification_revisions WHERE revised_by IS NULL), " +
				"revised_by, teacher_level) FROM chat_sessions",
			"1,active"},
		{"revisions go with their chat",
			[]string{"INSERT INTO chat_classification_revisions (id, chat_id, level, reason) VALUES " +
				"(gen_random_uuid(), '" + chatID + "', 'active', 'ten chars at least')",
				"DELETE FROM chat_sessions WHERE id = '" + chatID + "'"},
			"SELECT count(*) FROM chat_classification_revisions", "0"},
		{"a reply's sources round trip",
			[]string{"UPDATE chat_histories SET sources = '[{\"kind\": \"fetch\", \"title\": \"Newton\", " +
				"\"url\": \"https://example.org/n\"}]'::jsonb"},
			"SELECT sources->0->>'url' FROM chat_histories", "https://example.org/n"},
		{"an event's defaults and empty actor",
			[]string{"INSERT INTO analytics_events (event_id, name, occurred_at, source) VALUES " +
				"(gen_random_uuid(), 'user_logged_in', now(), 'api')"},
			"SELECT concat_ws(',', user_id, role, class_id, task_id, session_id, properties, " +
				"inserted_at IS NOT NULL) FROM analytics_events",
			"{},t"},
		{"an event ID counts once",
			[]string{
				"INSERT INTO analytics_events (event_id, name, occurred_at, source) VALUES " +
					"('" + image + "', 'user_logged_in', now(), 'api') ON CONFLICT (event_id) DO NOTHING",
				"INSERT INTO analytics_events (event_id, name, occurred_at, source) VALUES " +
					"('" + image + "', 'user_logged_in', now(), 'api') ON CONFLICT (event_id) DO NOTHING"},
			"SELECT count(*) FROM analytics_events", "1"},
		{"a user's removal keeps their events",
			[]string{"INSERT INTO analytics_events (event_id, name, occurred_at, source, user_id, properties) " +
				"VALUES (gen_random_uuid(), 'user_logged_in', now(), 'api', '" + adminID + "', '{\"role\": \"admin\"}')",
				"DELETE FROM users WHERE id = '" + adminID + "'"},
			"SELECT concat_ws(',', user_id, properties->>'role') FROM analytics_events", "admin"},
		{"a scheduler run's defaults",
			[]string{"INSERT INTO scheduler_runs (id, job_name, started_at, status) VALUES " +
				"(gen_random_uuid(), 'ended_task_check', now(), 'running')"},
			"SELECT concat_ws(',', items_found, items_enqueued, finished_at) FROM scheduler_runs", "0,0"},
		{"literacy question numbers start at 1001",
			[]string{"INSERT INTO literacy_questions (id, title, type, prompt, rubric, max_score) VALUES ('" +
				question + "', 'Rivers', 'ESSAY', '<p>Why?</p>', 'r', 5)"},
			"SELECT number FROM literacy_questions", "1001"},
		{"a deleted question leaves the answer's snapshot and its images",
			[]string{"INSERT INTO literacy_questions (id, title, type, prompt, rubric, max_score) VALUES ('" +
				question + "', 'Rivers', 'ESSAY', '<p>Why?</p>', 'r', 5)",
				"INSERT INTO literacy_images (id, question_id, object_key, content_type, size_bytes) VALUES ('" +
					image + "', '" + question + "', 'literacy-images/" + image + "', 'image/png', 10)",
				"INSERT INTO literacy_attempts (id, student_id, status, submitted_at) VALUES ('" + attempt +
					"', '" + studentID + "', 'SUBMITTED', now())",
				"INSERT INTO literacy_answers (id, attempt_id, position, question_id, q_type, q_prompt, " +
					"q_rubric, q_max_score, essay_text, grading_status) VALUES (gen_random_uuid(), '" + attempt +
					"', 1, '" + question + "', 'ESSAY', '<p>Why?</p>', 'r', 5, 'Because.', 'PENDING')",
				"DELETE FROM literacy_questions WHERE id = '" + question + "'"},
			"SELECT concat_ws(',', question_id, q_prompt, (SELECT count(*) FROM literacy_images " +
				"WHERE question_id IS NULL)) FROM literacy_answers",
			"<p>Why?</p>,1"},
		{"answers go with their attempt",
			[]string{"INSERT INTO literacy_attempts (id, student_id) VALUES ('" + attempt + "', '" + studentID + "')",
				"INSERT INTO literacy_answers (id, attempt_id, position, q_type, q_prompt, q_max_score, " +
					"essay_text, grading_status) VALUES (gen_random_uuid(), '" + attempt + "', 1, 'ESSAY', " +
					"'<p>Why?</p>', 5, 'Because.', 'PENDING')",
				"DELETE FROM literacy_attempts WHERE id = '" + attempt + "'"},
			"SELECT count(*) FROM literacy_answers", "0"},
		{"a chat image goes with its message, the rest with the chat",
			[]string{"INSERT INTO chat_images (id, class_id, session_id, message_id, object_key, content_type, " +
				"size_bytes) VALUES ('" + image + "', '" + classID + "', '" + chatID + "', '" + messageID +
				"', 'chat-images/a', 'image/png', 10), (gen_random_uuid(), '" + classID + "', '" + chatID +
				"', NULL, 'chat-images/b', 'image/jpeg', 20)",
				"DELETE FROM chat_histories WHERE id = '" + messageID + "'"},
			"SELECT count(*) FROM chat_images", "1"},
		{"the image sweeps' partial indexes", nil,
			"SELECT string_agg(indexname, ',' ORDER BY indexname) FROM pg_indexes WHERE indexname IN " +
				"('ix_chat_images_unattached_created_at', 'ix_literacy_answers_grading_queued')",
			"ix_chat_images_unattached_created_at,ix_literacy_answers_grading_queued"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db := migrated(t)
			exec(t, db, c.steps...)
			if got := one(t, db, c.query); got != c.want {
				t.Fatalf("%s\n got %q\nwant %q", c.query, got, c.want)
			}
		})
	}
}

// TestModelsMatchSchema: every GORM model's table and columns exist in the
// migrated schema, so a model change without its migration fails here.
// A new model goes in this list.
func TestModelsMatchSchema(t *testing.T) {
	db := testDB(t)
	migrate(t, db)
	models := []any{
		model.User{}, model.Class{}, model.Enrollment{}, model.Task{}, model.ClassMaterial{},
		model.TaskImage{}, model.ChatImage{}, model.TutorAgent{}, model.ChatSession{},
		model.ChatClassificationRevision{}, model.ChatHistory{}, model.SessionAnalytics{},
		model.TokenBlacklist{}, model.AIConnection{}, model.AIPrompt{}, model.AnalyticsEvent{},
		model.SchedulerRun{}, model.SchoolSettings{}, model.LiteracyGrader{}, model.LiteracyAttempt{},
		model.LiteracyAnswer{}, model.LiteracyQuestion{}, model.LiteracyImage{},
	}
	cache := &sync.Map{}
	for _, m := range models {
		name := reflect.TypeOf(m).Name()
		t.Run(name, func(t *testing.T) {
			s, err := schema.Parse(m, cache, schema.NamingStrategy{})
			if err != nil {
				t.Fatal(err)
			}
			have := columns(t, db, s.Table)
			if len(have) == 0 {
				t.Fatalf("table %q is not in the schema", s.Table)
			}
			var missing []string
			for _, f := range s.Fields {
				if f.DBName != "" && !have[f.DBName] {
					missing = append(missing, f.DBName)
				}
			}
			sort.Strings(missing)
			if len(missing) > 0 {
				t.Fatalf("%s: columns not in table %q: %s", name, s.Table, strings.Join(missing, ", "))
			}
		})
	}
}

func columns(t *testing.T, db *sql.DB, table string) map[string]bool {
	t.Helper()
	rows, err := db.Query("SELECT column_name FROM information_schema.columns "+
		"WHERE table_schema = 'public' AND table_name = $1", table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			t.Fatal(err)
		}
		have[c] = true
	}
	return have
}
