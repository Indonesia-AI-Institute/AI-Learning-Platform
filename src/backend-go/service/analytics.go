package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

// AnalyticsService covers the Python SessionAnalyticsService and
// PromptClassificationService. The aggregate queries are written to match
// the SQL SQLAlchemy generated for them, so groups come back in the same
// order. Every teacher-facing query is scoped to the teacher's own courses.
type AnalyticsService struct{ db *gorm.DB }

func NewAnalyticsService(db *gorm.DB) *AnalyticsService { return &AnalyticsService{db: db} }

// Finalize aggregates a session's messages into session_analytics; it runs
// when the student ends the session.
func (s *AnalyticsService) Finalize(ctx context.Context, sess *model.ChatSession) error {
	db := s.db.WithContext(ctx)

	var prompts []string
	if err := db.Model(&model.ChatHistory{}).Where("session_id = ? AND role = ?", sess.ID, model.MessageRoleUser).
		Pluck("content", &prompts).Error; err != nil {
		return err
	}
	avg := 0.0
	if len(prompts) > 0 {
		total := 0
		for _, p := range prompts {
			total += utf8.RuneCountInString(p)
		}
		avg = float64(total) / float64(len(prompts))
	}

	var span struct{ First, Last *time.Time }
	if err := db.Model(&model.ChatHistory{}).Select("MIN(created_at) AS first, MAX(created_at) AS last").
		Where("session_id = ?", sess.ID).Scan(&span).Error; err != nil {
		return err
	}
	duration := 0
	if span.First != nil && span.Last != nil && !span.First.Equal(*span.Last) {
		duration = int(span.Last.Sub(*span.First).Seconds())
	}

	var tokens struct{ In, Out int }
	if err := db.Model(&model.ChatHistory{}).
		Select("COALESCE(SUM(input_tokens), 0) AS \"in\", COALESCE(SUM(output_tokens), 0) AS \"out\"").
		Where("session_id = ? AND role = ?", sess.ID, model.MessageRoleAssistant).Scan(&tokens).Error; err != nil {
		return err
	}

	var finishReason *string
	var meta []sql.NullString
	if err := db.Model(&model.ChatHistory{}).Where("session_id = ? AND role = ?", sess.ID, model.MessageRoleAssistant).
		Order("message_index DESC").Limit(1).Pluck("message_metadata", &meta).Error; err != nil {
		return err
	}
	if len(meta) == 1 && meta[0].Valid {
		var m map[string]any
		if json.Unmarshal([]byte(meta[0].String), &m) == nil {
			if fr, ok := m["finish_reason"].(string); ok {
				finishReason = &fr
			}
		}
	}

	now := utils.Now()
	fields := map[string]any{
		"total_prompts":            len(prompts),
		"avg_prompt_length":        utils.PyRound(avg, 2),
		"session_duration_seconds": duration,
		"prompt_tokens":            tokens.In,
		"completion_tokens":        tokens.Out,
		"total_tokens":             tokens.In + tokens.Out,
		"finish_reason":            finishReason,
	}
	res := db.Model(&model.SessionAnalytics{}).Where("chat_session_id = ?", sess.ID).
		Updates(withField(fields, "updated_at", now))
	if res.Error != nil || res.RowsAffected > 0 {
		return res.Error
	}
	row := model.SessionAnalytics{
		ID: uuid.New(), ChatSessionID: sess.ID, UserID: sess.StudentID, TaskID: sess.TaskID,
		TotalPrompts: len(prompts), AvgPromptLength: utils.PyRound(avg, 2), SessionDurationSeconds: duration,
		PromptTokens: tokens.In, CompletionTokens: tokens.Out, TotalTokens: tokens.In + tokens.Out,
		FinishReason: finishReason, CreatedAt: &now, UpdatedAt: &now,
	}
	return db.Create(&row).Error
}

func withField(m map[string]any, k string, v any) map[string]any {
	m[k] = v
	return m
}

func (s *AnalyticsService) ForUser(ctx context.Context, userID uuid.UUID) (*model.AnalyticsResponse, error) {
	var r struct {
		Sessions, Prompts, PromptTokens, CompletionTokens, Tokens, Duration int64
		Avg                                                                 float64
		LastActive                                                          *time.Time
	}
	err := s.db.WithContext(ctx).Raw(`
		SELECT count(id) AS sessions,
		       coalesce(sum(total_prompts), 0) AS prompts,
		       coalesce(sum(prompt_tokens), 0) AS prompt_tokens,
		       coalesce(sum(completion_tokens), 0) AS completion_tokens,
		       coalesce(sum(total_tokens), 0) AS tokens,
		       coalesce(avg(avg_prompt_length), 0.0) AS avg,
		       coalesce(sum(session_duration_seconds), 0) AS duration,
		       max(created_at) AS last_active
		FROM session_analytics WHERE user_id = ?`, userID).Scan(&r).Error
	if err != nil {
		return nil, err
	}
	return &model.AnalyticsResponse{
		TotalSessions: r.Sessions, TotalPrompts: r.Prompts, TotalPromptTokens: r.PromptTokens,
		TotalCompletionTokens: r.CompletionTokens, TotalTokens: r.Tokens,
		AvgPromptLength: utils.PyFloat(utils.PyRound(r.Avg, 2)), TotalDurationSeconds: r.Duration,
		LastActive: utils.PyTimePtr(r.LastActive),
	}, nil
}

type studentRow struct {
	UserID                    uuid.UUID
	Sessions, Prompts, Tokens int64
	Avg                       float64
	Duration                  int64
	LastActive                *time.Time
}

const studentAggregate = `
	SELECT session_analytics.user_id AS user_id,
	       count(session_analytics.id) AS sessions,
	       coalesce(sum(session_analytics.total_prompts), 0) AS prompts,
	       coalesce(sum(session_analytics.total_tokens), 0) AS tokens,
	       coalesce(avg(session_analytics.avg_prompt_length), 0.0) AS avg,
	       coalesce(sum(session_analytics.session_duration_seconds), 0) AS duration,
	       max(session_analytics.created_at) AS last_active
	FROM session_analytics `

func (s *AnalyticsService) students(ctx context.Context, query string, args ...any) ([]model.StudentAnalytics, error) {
	var rows []studentRow
	if err := s.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]model.StudentAnalytics, len(rows))
	for i, r := range rows {
		out[i] = model.StudentAnalytics{
			StudentID: r.UserID.String(), TotalSessions: r.Sessions, TotalPrompts: r.Prompts, TotalTokens: r.Tokens,
			AvgPromptLength: utils.PyFloat(utils.PyRound(r.Avg, 2)), TotalDurationSeconds: r.Duration,
			LastActive: utils.IsoTimePtr(r.LastActive),
		}
	}
	return out, nil
}

// ownedBy limits a query joined to courses to one teacher's courses; a nil
// teacher (an admin's scope) leaves it unlimited. It returns the SQL to
// append to the WHERE clause and its arguments.
func ownedBy(teacherID *uuid.UUID) (string, []any) {
	if teacherID == nil {
		return "", nil
	}
	return " AND courses.teacher_id = ?", []any{*teacherID}
}

func (s *AnalyticsService) ForClass(ctx context.Context, classID uuid.UUID, teacherID *uuid.UUID) ([]model.StudentAnalytics, error) {
	scope, args := ownedBy(teacherID)
	return s.students(ctx, studentAggregate+`
		JOIN chat_sessions ON session_analytics.chat_session_id = chat_sessions.id
		JOIN tasks ON session_analytics.task_id = tasks.id
		JOIN courses ON tasks.course_id = courses.id
		JOIN classes ON courses.id = classes.course_id
		WHERE classes.id = ?`+scope+`
		GROUP BY session_analytics.user_id`, append([]any{classID}, args...)...)
}

func (s *AnalyticsService) ForTask(ctx context.Context, taskID uuid.UUID, teacherID *uuid.UUID) ([]model.StudentAnalytics, error) {
	scope, args := ownedBy(teacherID)
	return s.students(ctx, studentAggregate+`
		JOIN tasks ON session_analytics.task_id = tasks.id
		JOIN courses ON tasks.course_id = courses.id
		WHERE session_analytics.task_id = ?`+scope+`
		GROUP BY session_analytics.user_id`, append([]any{taskID}, args...)...)
}

func (s *AnalyticsService) ForSession(ctx context.Context, sessionID uuid.UUID) (*model.SessionAnalyticsDetail, error) {
	var a model.SessionAnalytics
	res := s.db.WithContext(ctx).Where("chat_session_id = ?", sessionID).Limit(1).Find(&a)
	if res.Error != nil || res.RowsAffected == 0 {
		return nil, res.Error
	}
	return &model.SessionAnalyticsDetail{
		SessionID: sessionID.String(), StudentID: a.UserID.String(), TaskID: a.TaskID.String(),
		TotalPrompts: a.TotalPrompts, AvgPromptLength: utils.PyFloat(a.AvgPromptLength),
		SessionDurationSeconds: a.SessionDurationSeconds, PromptTokens: a.PromptTokens,
		CompletionTokens: a.CompletionTokens, TotalTokens: a.TotalTokens, FinishReason: a.FinishReason,
		CreatedAt: utils.IsoTimePtr(a.CreatedAt), UpdatedAt: utils.IsoTimePtr(a.UpdatedAt),
	}, nil
}

// ---- prompt classifications ----

func (s *AnalyticsService) SaveClassification(ctx context.Context, msg *model.ChatHistory, sess *model.ChatSession, f model.ClassificationFlags) error {
	now := utils.Now()
	row := model.PromptClassification{
		ID: uuid.New(), ChatHistoryID: msg.ID, SessionID: sess.ID, StudentID: sess.StudentID, TaskID: sess.TaskID,
		IsDirectAnswer: f.DirectAnswer, IsExplanation: f.Explanation, IsStepByStep: f.StepByStep, IsExample: f.Example,
		IsRewrite: f.Rewrite, IsFeedback: f.Feedback, IsSummary: f.Summary, IsTranslation: f.Translation,
		IsBrainstorm: f.Brainstorm, CreatedAt: &now,
	}
	return s.db.WithContext(ctx).Create(&row).Error
}

const classificationAggregate = `
	SELECT prompt_classifications.student_id AS student_id,
	       users.full_name AS student_name,
	       count(prompt_classifications.id) AS total_prompts,
	       coalesce(sum(CAST(prompt_classifications.is_direct_answer AS INTEGER)), 0) AS direct_answer,
	       coalesce(sum(CAST(prompt_classifications.is_explanation AS INTEGER)), 0) AS explanation,
	       coalesce(sum(CAST(prompt_classifications.is_step_by_step AS INTEGER)), 0) AS step_by_step,
	       coalesce(sum(CAST(prompt_classifications.is_example AS INTEGER)), 0) AS example,
	       coalesce(sum(CAST(prompt_classifications.is_rewrite AS INTEGER)), 0) AS rewrite,
	       coalesce(sum(CAST(prompt_classifications.is_feedback AS INTEGER)), 0) AS feedback,
	       coalesce(sum(CAST(prompt_classifications.is_summary AS INTEGER)), 0) AS summary,
	       coalesce(sum(CAST(prompt_classifications.is_translation AS INTEGER)), 0) AS translation,
	       coalesce(sum(CAST(prompt_classifications.is_brainstorm AS INTEGER)), 0) AS brainstorm
	FROM prompt_classifications JOIN users ON prompt_classifications.student_id = users.id `

const classificationGroup = ` GROUP BY prompt_classifications.student_id, users.full_name`

type classificationRow struct {
	StudentID    uuid.UUID
	StudentName  string
	TotalPrompts int64
	DirectAnswer, Explanation, StepByStep, Example, Rewrite,
	Feedback, Summary, Translation, Brainstorm int64
}

func (r classificationRow) stats(withStudent bool) model.ClassificationStats {
	total := r.TotalPrompts
	if total == 0 {
		total = 1
	}
	pct := func(n int64) utils.PyFloat { return utils.PyFloat(utils.PyRound(float64(n)/float64(total)*100, 1)) }
	out := model.ClassificationStats{
		TotalPrompts: r.TotalPrompts, DirectAnswerPct: pct(r.DirectAnswer), ExplanationPct: pct(r.Explanation),
		StepByStepPct: pct(r.StepByStep), ExamplePct: pct(r.Example), RewritePct: pct(r.Rewrite),
		FeedbackPct: pct(r.Feedback), SummaryPct: pct(r.Summary), TranslationPct: pct(r.Translation),
		BrainstormPct: pct(r.Brainstorm),
	}
	if withStudent {
		id, name := r.StudentID.String(), r.StudentName
		out.StudentID, out.StudentName = &id, &name
	}
	return out
}

func (s *AnalyticsService) classifications(ctx context.Context, query string, args ...any) ([]model.ClassificationStats, error) {
	var rows []classificationRow
	if err := s.db.WithContext(ctx).Raw(query, args...).Scan(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]model.ClassificationStats, len(rows))
	for i, r := range rows {
		out[i] = r.stats(true)
	}
	return out, nil
}

const teacherScope = `
	JOIN tasks ON prompt_classifications.task_id = tasks.id
	JOIN courses ON tasks.course_id = courses.id `

func (s *AnalyticsService) ClassificationsByTask(ctx context.Context, taskID uuid.UUID, teacherID *uuid.UUID) ([]model.ClassificationStats, error) {
	scope, args := ownedBy(teacherID)
	return s.classifications(ctx, classificationAggregate+teacherScope+
		`WHERE prompt_classifications.task_id = ?`+scope+classificationGroup, append([]any{taskID}, args...)...)
}

func (s *AnalyticsService) ClassificationsByClass(ctx context.Context, classID uuid.UUID, teacherID *uuid.UUID) ([]model.ClassificationStats, error) {
	scope, args := ownedBy(teacherID)
	return s.classifications(ctx, classificationAggregate+teacherScope+
		`JOIN classes ON courses.id = classes.course_id
		WHERE classes.id = ?`+scope+classificationGroup, append([]any{classID}, args...)...)
}

func (s *AnalyticsService) ClassificationsByCourse(ctx context.Context, courseID uuid.UUID, teacherID *uuid.UUID) ([]model.ClassificationStats, error) {
	scope, args := ownedBy(teacherID)
	return s.classifications(ctx, classificationAggregate+teacherScope+
		`WHERE tasks.course_id = ?`+scope+classificationGroup, append([]any{courseID}, args...)...)
}

func (s *AnalyticsService) ClassificationsByStudent(ctx context.Context, studentID uuid.UUID, teacherID *uuid.UUID) ([]model.ClassificationStats, error) {
	scope, args := ownedBy(teacherID)
	out, err := s.classifications(ctx, classificationAggregate+teacherScope+
		`WHERE prompt_classifications.student_id = ?`+scope+classificationGroup, append([]any{studentID}, args...)...)
	if len(out) > 1 {
		out = out[:1]
	}
	return out, err
}

// MyClassifications is the student's own distribution, or nil without data.
func (s *AnalyticsService) MyClassifications(ctx context.Context, studentID uuid.UUID) (*model.ClassificationStats, error) {
	var rows []classificationRow
	err := s.db.WithContext(ctx).Raw(classificationAggregate+
		`WHERE prompt_classifications.student_id = ?`+classificationGroup, studentID).Scan(&rows).Error
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	st := rows[0].stats(false)
	return &st, nil
}
