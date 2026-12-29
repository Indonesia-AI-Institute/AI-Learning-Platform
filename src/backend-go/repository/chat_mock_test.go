package repository

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	. "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

func chatIDs(l []model.ChatSession) any {
	return views(l, func(c model.ChatSession) uuid.UUID { return c.ID })
}

func TestSessionRepository(t *testing.T) {
	row := Row{"id": u1, "student_id": u2, "task_id": u3}
	open := func(db *gorm.DB) (any, error) {
		c, created, err := NewSessionRepository(db).Open(bg, u2, u3)
		if c == nil {
			return nil, err
		}
		return []any{c.ID, created}, err
	}
	insert := func(n int64) Step {
		return X(`INSERT INTO "chat_sessions" … ON CONFLICT ("student_id","task_id") DO NOTHING`, n)
	}
	find := Q(`FROM "chat_sessions" WHERE student_id = $1 AND task_id = $2`, row)
	const started = `EXISTS (SELECT 1 FROM chat_histories h WHERE h.session_id = `
	runRepo(t, []repoCase{
		{"the first open creates the chat", append(Committed(insert(1)), find), open, []any{u1, true}, nil},
		{"a second open returns the same chat (D-024)", append(Committed(insert(0)), find), open, []any{u1, false}, nil},
		{"get", []Step{Q(`FROM "chat_sessions" WHERE id = $1`, row)},
			func(db *gorm.DB) (any, error) { c, err := NewSessionRepository(db).Get(bg, u1); return c != nil, err }, true, nil},
		{"a student's started chats", []Step{Q(`WHERE student_id = $1 AND `+started+`chat_sessions.id … ORDER BY created_at DESC LIMIT $2 OFFSET $3`, row).With(u2, 10, 5)},
			func(db *gorm.DB) (any, error) {
				l, err := NewSessionRepository(db).ListByStudent(bg, u2, 5, 10)
				return chatIDs(l), err
			}, []uuid.UUID{u1}, nil},
		{"chats on tasks", []Step{Q(`WHERE student_id = $1 AND task_id IN ($2)`, row).With(u2, u3)},
			func(db *gorm.DB) (any, error) {
				l, err := NewSessionRepository(db).ListByStudentTasks(bg, u2, []uuid.UUID{u3})
				return chatIDs(l), err
			}, []uuid.UUID{u1}, nil},
		{"chats on no tasks, no query", nil,
			func(db *gorm.DB) (any, error) {
				l, err := NewSessionRepository(db).ListByStudentTasks(bg, u2, nil)
				return len(l), err
			}, 0, nil},
		{"with messages", []Step{Q(`SELECT DISTINCT "session_id" FROM "chat_histories" WHERE session_id IN ($1,$2) AND role = $3`, Row{"session_id": u1}).With(u1, u2, "USER")},
			func(db *gorm.DB) (any, error) {
				return NewSessionRepository(db).WithMessages(bg, []uuid.UUID{u1, u2})
			}, map[uuid.UUID]bool{u1: true}, nil},
		{"with messages of no chats", nil,
			func(db *gorm.DB) (any, error) { return NewSessionRepository(db).WithMessages(bg, nil) }, map[uuid.UUID]bool{}, nil},
		{"prompt counts leave aborted ones out (S-8)", []Step{Q(`WHERE session_id IN ($1) AND role = $2 AND status <> $3 GROUP BY "session_id"`, Row{"session_id": u1, "n": 4}).With(u1, "USER", "ABORTED")},
			func(db *gorm.DB) (any, error) {
				return NewSessionRepository(db).PromptCounts(bg, []uuid.UUID{u1})
			}, map[uuid.UUID]int{u1: 4}, nil},
		{"prompt counts of no chats", nil,
			func(db *gorm.DB) (any, error) { return NewSessionRepository(db).PromptCounts(bg, nil) }, map[uuid.UUID]int{}, nil},
		{"store a context summary", Committed(X(`UPDATE "chat_sessions" SET "context_summary"=$1,"context_summary_until"=$2 WHERE id = $3`, 1).With("s", 12, u1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewSessionRepository(db).SetContextSummary(bg, u1, "s", 12)
			}, nil, nil},
		{"complete once", []Step{X(`UPDATE chat_sessions s SET … WHERE s.id = $4 AND s.completed_at IS NULL AND `+started+`s.id`, 1).With(at, model.CompletedByStudent, at, u1)},
			func(db *gorm.DB) (any, error) {
				return NewSessionRepository(db).Complete(bg, u1, at, model.CompletedByStudent)
			}, true, nil},
		{"complete again changes nothing", []Step{X(`UPDATE chat_sessions s`, 0)},
			func(db *gorm.DB) (any, error) {
				return NewSessionRepository(db).Complete(bg, u1, at, model.CompletedByStudent)
			}, false, nil},
		{"complete at the task's end (E-3)", []Step{Q(`WHERE s.task_id = $3 AND s.completed_at IS NULL AND `+started+`s.id … RETURNING s.*`, row).With(at, model.CompletedByTaskEnd, u3)},
			func(db *gorm.DB) (any, error) {
				l, err := NewSessionRepository(db).CompleteForTaskEnd(bg, u3, at)
				return chatIDs(l), err
			}, []uuid.UUID{u1}, nil},
		{"reopen chats the task's end closed (E-5)", Committed(X(`UPDATE "chat_sessions" SET "completed_at"=$1,"completed_by"=$2,"updated_at"=now() WHERE task_id IN ($3) AND completed_by = $4`, 2).
			With(nil, nil, u3, model.CompletedByTaskEnd)),
			func(db *gorm.DB) (any, error) {
				return NewSessionRepository(db).ReopenTaskEnd(bg, []uuid.UUID{u3})
			}, int64(2), nil},
		{"reopen no tasks", nil,
			func(db *gorm.DB) (any, error) { return NewSessionRepository(db).ReopenTaskEnd(bg, nil) }, int64(0), nil},
		{"list for a teacher on one task", []Step{
			Q(`JOIN tasks … JOIN classes … WHERE classes.owner_id = $1 AND chat_sessions.student_id = $2 AND chat_sessions.task_id = $3 ORDER BY chat_sessions.created_at DESC`, row).With(u4, u2, u3, 10),
			Q(`FROM "tasks" WHERE "tasks"."id" = $1`, Row{"id": u3, "title": "Essay"})},
			func(db *gorm.DB) (any, error) {
				l, err := NewSessionRepository(db).ListForTeacher(bg, &u4, u2, &u3, 0, 10)
				if err != nil {
					return nil, err
				}
				return views(l, func(c model.ChatSession) string { return c.Task.Title }), nil
			}, []string{"Essay"}, nil},
		{"get for an admin has no owner filter", []Step{Q(`JOIN classes ON tasks.class_id = classes.id WHERE chat_sessions.id = $1`, row).With(u1, 1)},
			func(db *gorm.DB) (any, error) {
				c, err := NewSessionRepository(db).GetForTeacher(bg, u1, nil)
				return c != nil, err
			}, true, nil},
	})
}

func TestChatHistoryRepository(t *testing.T) {
	row := Row{"id": u1, "content": "hi"}
	texts := func(l []model.ChatHistory) any {
		return views(l, func(m model.ChatHistory) string { return m.Content })
	}
	last := func(db *gorm.DB) (any, error) {
		m, err := NewChatHistoryRepository(db).LastMessage(bg, u2)
		if m == nil {
			return nil, err
		}
		return m.Content, err
	}
	index := func(db *gorm.DB) (any, error) { return NewChatHistoryRepository(db).LastMessageIndex(bg, u2) }
	runRepo(t, []repoCase{
		{"last index", []Step{Q(`SELECT MAX(message_index) FROM "chat_histories" WHERE session_id = $1`, Row{"max": 7})}, index, 7, nil},
		{"last index of an empty chat", []Step{Q(`SELECT MAX(message_index)`, Row{"max": nil})}, index, 0, nil},
		{"create", Committed(X(`INSERT INTO "chat_histories"`, 1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewChatHistoryRepository(db).Create(bg, &model.ChatHistory{ID: u1})
			}, nil, nil},
		{"update", Committed(X(`UPDATE "chat_histories" SET "status"=$1,"updated_at"=$2 WHERE id = $3`, 1).With("COMPLETED", Any, u1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewChatHistoryRepository(db).Update(bg, u1, map[string]any{"status": model.MessageCompleted})
			}, nil, nil},
		{"append content", Committed(X(`SET "content"=content || $1,"updated_at"=$2 WHERE id = $3`, 1).With("more", Any, u1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewChatHistoryRepository(db).AppendContent(bg, u1, "more")
			}, nil, nil},
		{"context leaves aborted replies out", []Step{Q(`WHERE session_id = $1 AND status <> $2 ORDER BY message_index ASC`, row).With(u2, "ABORTED")},
			func(db *gorm.DB) (any, error) {
				l, err := NewChatHistoryRepository(db).ListForContext(bg, u2)
				return texts(l), err
			}, []string{"hi"}, nil},
		{"every message", []Step{Q(`WHERE session_id = $1 ORDER BY message_index ASC`, row).With(u2)},
			func(db *gorm.DB) (any, error) {
				l, err := NewChatHistoryRepository(db).ListMessages(bg, u2)
				return texts(l), err
			}, []string{"hi"}, nil},
		{"last message", []Step{Q(`ORDER BY message_index DESC LIMIT $2`, row)}, last, "hi", nil},
		{"last message of an empty chat", []Step{Q(`ORDER BY message_index DESC`)}, last, nil, nil},
	})
}

func TestChatImageRepository(t *testing.T) {
	key := Row{"object_key": "k"}
	ids := []uuid.UUID{u1}
	get := func(db *gorm.DB) (any, error) { i, err := NewChatImageRepository(db).Get(bg, u1); return i != nil, err }
	runRepo(t, []repoCase{
		{"create", Committed(X(`INSERT INTO "chat_images"`, 1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewChatImageRepository(db).Create(bg, &model.ChatImage{ID: u1})
			}, nil, nil},
		{"get", []Step{Q(`FROM "chat_images" WHERE id = $1`, Row{"id": u1})}, get, true, nil},
		{"get a missing image", []Step{Q(`FROM "chat_images" WHERE id = $1`)}, get, false, nil},
		{"attach unattached images of the chat", Committed(X(`UPDATE "chat_images" SET "message_id"=$1,"updated_at"=$2 WHERE id IN ($3) AND session_id = $4 AND message_id IS NULL`, 1).With(u3, Any, u1, u2)),
			func(db *gorm.DB) (any, error) { return NewChatImageRepository(db).Attach(bg, u2, u3, ids) }, int64(1), nil},
		{"attach nothing", nil,
			func(db *gorm.DB) (any, error) { return NewChatImageRepository(db).Attach(bg, u2, u3, nil) }, int64(0), nil},
		{"count unattached", []Step{N(`WHERE id IN ($1) AND session_id = $2 AND message_id IS NULL`, 1)},
			func(db *gorm.DB) (any, error) { return NewChatImageRepository(db).Unattached(bg, u2, ids) }, int64(1), nil},
		{"count none", nil,
			func(db *gorm.DB) (any, error) { return NewChatImageRepository(db).Unattached(bg, u2, nil) }, int64(0), nil},
		{"by chat, oldest first", []Step{Q(`WHERE session_id = $1 AND message_id IS NOT NULL ORDER BY created_at ASC, id ASC`, Row{"id": u1})},
			func(db *gorm.DB) (any, error) {
				l, err := NewChatImageRepository(db).BySession(bg, u2)
				return views(l, func(i model.ChatImage) uuid.UUID { return i.ID }), err
			}, ids, nil},
		{"keys by class", []Step{Q(`SELECT "object_key" FROM "chat_images" WHERE class_id = $1`, key)},
			func(db *gorm.DB) (any, error) { return NewChatImageRepository(db).ObjectKeysByClass(bg, u2) }, []string{"k"}, nil},
		{"keys by task", []Step{Q(`WHERE session_id IN (SELECT "id" FROM "chat_sessions" WHERE task_id = $1)`, key)},
			func(db *gorm.DB) (any, error) { return NewChatImageRepository(db).ObjectKeysByTask(bg, u3) }, []string{"k"}, nil},
		{"delete unattached", []Step{Q(`DELETE FROM chat_images WHERE message_id IS NULL AND created_at < $1 RETURNING object_key`, key).With(at)},
			func(db *gorm.DB) (any, error) { return NewChatImageRepository(db).DeleteUnattached(bg, at) }, []string{"k"}, nil},
	})
}

func TestICAPRepository(t *testing.T) {
	chat, task := Row{"id": u1, "task_id": u3}, Row{"id": u3, "title": "Essay"}
	chatQ, taskQ := Q(`FROM "chat_sessions" WHERE id = $1`, chat), Q(`FROM "tasks" WHERE id = $1`, task)
	msgs := Q(`FROM "chat_histories" WHERE session_id = $1 AND status = $2 ORDER BY message_index ASC`, Row{"id": u2, "content": "hi"}).With(u1, "COMPLETED")
	images := Q(`FROM "chat_images" WHERE session_id = $1 AND message_id IS NOT NULL`, Row{"id": u3, "message_id": u2}, Row{"id": u4, "message_id": u2})
	source := func(db *gorm.DB) (any, error) {
		s, err := NewICAPRepository(db).Source(bg, u1)
		if s == nil {
			return nil, err
		}
		return []any{s.Chat.ID, s.Task.Title, len(s.Messages), s.Images}, err
	}
	const set = `UPDATE "chat_sessions" SET `
	runRepo(t, []repoCase{
		{"source", []Step{chatQ, taskQ, msgs, images}, source, []any{u1, "Essay", 1, map[uuid.UUID]int{u2: 2}}, nil},
		{"source of a missing chat", []Step{Q(`FROM "chat_sessions"`)}, source, nil, nil},
		{"source of a chat whose task is gone", []Step{chatQ, Q(`FROM "tasks"`)}, source, nil, nil},
		{"mark queued keeps a Ready chat Ready", Committed(X(set+`"ai_queued_at"=$1,"ai_status"=CASE WHEN ai_status = $2 THEN ai_status ELSE $3 END WHERE id = $4`, 1).With(at, "ready", "pending", u1)),
			func(db *gorm.DB) (any, error) { return nil, NewICAPRepository(db).MarkQueued(bg, u1, at) }, nil, nil},
		{"count a re-run (D-028 Q-3)", Committed(X(set+`"ai_requeues"=ai_requeues + 1 WHERE id = $1 AND ai_status = $2`, 1).With(u1, "failed")),
			func(db *gorm.DB) (any, error) { return nil, NewICAPRepository(db).StartRerun(bg, u1) }, nil, nil},
		{"save a result", Committed(X(set+`"ai_at"=$1,"ai_error"=$2,"ai_failed_at"=$3,"ai_level"=$4,"ai_model"=$5,"ai_prompt_version"=$6,"ai_reason"=$7,"ai_requeues"=$8,"ai_source_hash"=$9,"ai_status"=$10 WHERE id = $11`, 1).
			With(at, nil, nil, "active", "m", 2, "why", 0, "h", "ready", u1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewICAPRepository(db).SaveResult(bg, u1, ICAPResult{Level: model.ICAPActive, Reason: "why", Model: "m", PromptVersion: 2, SourceHash: "h", At: at})
			}, nil, nil},
		{"a failure keeps an earlier level", Committed(X(set+`"ai_error"=$1,"ai_failed_at"=$2,"ai_status"=CASE WHEN ai_level IS NULL THEN $3 ELSE $4 END WHERE id = $5`, 1).With("provider_error", at, "failed", "ready", u1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewICAPRepository(db).SaveFailure(bg, u1, model.ICAPErrProvider, at)
			}, nil, nil},
		{"pending with an error", Committed(X(set+`"ai_error"=$1,"ai_status"=$2 WHERE id = $3 AND ai_status <> $4`, 1).With("no_model", "pending", u1, "ready")),
			func(db *gorm.DB) (any, error) {
				return nil, NewICAPRepository(db).SavePendingError(bg, u1, model.ICAPErrNoModel)
			}, nil, nil},
		{"stuck chats", []Step{Q(`completed_at IS NOT NULL AND … coalesce(ai_queued_at, completed_at) < $2 … ai_failed_at < $4 AND ai_requeues < $5 … ORDER BY completed_at ASC`, Row{"id": u1}).
			With("pending", at, "failed", at, 3)},
			func(db *gorm.DB) (any, error) { return NewICAPRepository(db).Stuck(bg, at, at, 3) }, []uuid.UUID{u1}, nil},
		{"reset failed chats", []Step{Q(`UPDATE chat_sessions SET ai_requeues = 0 WHERE ai_status = $1 RETURNING id`, Row{"id": u1}).With("failed")},
			func(db *gorm.DB) (any, error) { return NewICAPRepository(db).ResetFailed(bg) }, []uuid.UUID{u1}, nil},
		{"count failed", []Step{N(`WHERE ai_status = $1`, 2).With("failed")},
			func(db *gorm.DB) (any, error) { return NewICAPRepository(db).CountFailed(bg) }, int64(2), nil},
	})
}

func TestChatReviewRepository(t *testing.T) {
	list := func(f ChatFilter) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			rows, total, err := NewChatReviewRepository(db).ClassChats(bg, u4, f)
			if err != nil {
				return nil, err
			}
			return []any{views(rows, func(r ChatListRow) string { return r.StudentName }), total}, nil
		}
	}
	rows := func(where string) []Step {
		return []Step{N(`SELECT count(*) FROM chat_sessions s … `+where, 1),
			Q(`AS prompts, s.effective_level AS level … `+where+` … ORDER BY last_active DESC, s.id`, Row{"chat_id": u1, "student_name": "Ani"})}
	}
	ani := []any{[]string{"Ani"}, int64(1)}
	head := Q(`FROM chat_sessions s … LEFT JOIN users rv … WHERE s.id = $1`, Row{"class_id": u4, "task_title": "Essay", "prompts": 2})
	chat := Q(`FROM "chat_sessions" WHERE id = $1`, Row{"id": u1})
	review := func(db *gorm.DB) (any, error) {
		r, err := NewChatReviewRepository(db).Review(bg, u1)
		if r == nil {
			return nil, err
		}
		return []any{r.ClassID, r.TaskTitle, r.Prompts, len(r.Messages), r.Images}, err
	}
	runRepo(t, []repoCase{
		{"every chat", rows(`t.class_id = $1`), list(ChatFilter{Limit: 10}), ani, nil},
		{"a task's AI chats by student", rows(`(u.full_name ILIKE $2 OR u.id_number ILIKE $3)) AND s.task_id = $4 AND s.teacher_level IS NULL`),
			list(ChatFilter{Search: "an", TaskID: &u3, Classifier: "ai", Limit: 10}), ani, nil},
		{"revised by a teacher", rows(`s.teacher_level IS NOT NULL`), list(ChatFilter{Classifier: "teacher", Limit: 10}), ani, nil},
		{"review", []Step{head, chat, Q(`FROM "chat_histories" WHERE session_id = $1 AND status <> $2`, Row{"id": u2}),
			Q(`FROM "chat_images"`, Row{"id": u3, "message_id": u2})}, review,
			[]any{u4, "Essay", int64(2), 1, map[uuid.UUID][]uuid.UUID{u2: {u3}}}, nil},
		{"review a missing chat", []Step{Q(`FROM chat_sessions s`)}, review, nil, nil},
		{"review a chat deleted in between", []Step{head, Q(`FROM "chat_sessions" WHERE id = $1`)}, review, nil, nil},
		{"revise keeps a history row (p.29)", Committed(
			X(`UPDATE "chat_sessions" SET "revised_at"=$1,"revised_by"=$2,"teacher_level"=$3,"teacher_reason"=$4 WHERE id = $5`, 1).With(at, u4, "passive", "why", u1),
			X(`INSERT INTO "chat_classification_revisions"`, 1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewChatReviewRepository(db).Revise(bg, u1, model.ICAPPassive, "why", u4, at)
			}, nil, nil},
	})
}

func TestSchedulerAndEventRepositories(t *testing.T) {
	runRepo(t, []repoCase{
		{"start a run", Committed(X(`INSERT INTO "scheduler_runs"`, 1)),
			func(db *gorm.DB) (any, error) {
				id, err := NewSchedulerRunRepository(db).Start(bg, "job", at)
				return id != uuid.Nil, err
			}, true, nil},
		{"finish a run", Committed(X(`UPDATE "scheduler_runs" SET "error"=$1,"finished_at"=$2,"items_enqueued"=$3,"items_found"=$4,"status"=$5 WHERE id = $6`, 1).With(nil, at, 1, 2, "succeeded", u1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewSchedulerRunRepository(db).Finish(bg, u1, model.RunSucceeded, 2, 1, nil, at)
			}, nil, nil},
		{"a paused tick (SC-7)", Committed(X(`INSERT INTO "scheduler_runs"`, 1)),
			func(db *gorm.DB) (any, error) { return nil, NewSchedulerRunRepository(db).Paused(bg, "job", at) }, nil, nil},
		{"failures in a row (SC-5)", []Step{Q(`SELECT "status" FROM "scheduler_runs" WHERE job_name = $1 AND status IN ($2,$3) ORDER BY started_at DESC LIMIT $4`,
			Row{"status": "failed"}, Row{"status": "failed"}, Row{"status": "succeeded"}).With("job", "succeeded", "failed", 3)},
			func(db *gorm.DB) (any, error) { return NewSchedulerRunRepository(db).ConsecutiveFailures(bg, "job") }, 2, nil},
		{"an event is stored once (D-040)", Committed(X(`INSERT INTO "analytics_events" … ON CONFLICT ("event_id") DO NOTHING`, 0)),
			func(db *gorm.DB) (any, error) {
				return nil, NewAnalyticsEventRepository(db).Insert(bg, &model.AnalyticsEvent{EventID: u1, OccurredAt: at})
			}, nil, nil},
	})
}

func TestStudentAndAdminDashboards(t *testing.T) {
	since := at.Add(-time.Hour)
	admin := func(f func(AdminInsightsRepository) (any, error)) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) { return f(NewAdminInsightsRepository(db)) }
	}
	runRepo(t, []repoCase{
		{"student: classes by name", []Step{Q(`FROM enrollments AS e JOIN classes c … WHERE e.student_id = $1 ORDER BY c.name ASC`, Row{"id": u1, "name": "7A"})},
			func(db *gorm.DB) (any, error) { return NewStudentDashboardRepository(db).Classes(bg, u2) }, []StudentClassRow{{ID: u1, Name: "7A"}}, nil},
		{"student: active tasks", []Step{Q(`AND t.is_active WHERE e.student_id = $1 ORDER BY t.due_date ASC NULLS LAST`, Row{"id": u3, "title": "Essay", "started": true})},
			func(db *gorm.DB) (any, error) { return NewStudentDashboardRepository(db).Tasks(bg, u2) }, []StudentTaskRow{{ID: u3, Title: "Essay", Started: true}}, nil},
		{"student: recent chats", []Step{Q(`JOIN enrollments e … WHERE s.student_id = $1 AND … ORDER BY s.updated_at DESC, s.id LIMIT $2`, Row{"session_id": u1, "messages": 6}).With(u2, 5)},
			func(db *gorm.DB) (any, error) { return NewStudentDashboardRepository(db).RecentChats(bg, u2, 5) }, []StudentChatRow{{SessionID: u1, Messages: 6}}, nil},
		{"class dates", []Step{Q(`SELECT start_date, end_date FROM "classes"`, Row{"start_date": at, "end_date": at})},
			admin(func(r AdminInsightsRepository) (any, error) { return r.ClassDates(bg) }), []ClassDates{{at, at}}, nil},
		{"chats since", []Step{N(`min(h.created_at)`, 3).With(since)},
			admin(func(r AdminInsightsRepository) (any, error) { return r.ChatsSince(bg, since) }), int64(3), nil},
		{"attempts waiting for grading", []Step{N(`a.status = 'SUBMITTED' AND NOT a.is_final`, 2)},
			admin(func(r AdminInsightsRepository) (any, error) { return r.AttemptsWaitingGrading(bg) }), int64(2), nil},
		{"unreachable providers (P-1)", []Step{N(`FROM "ai_connections" WHERE status = 'unreachable'`, 1)},
			admin(func(r AdminInsightsRepository) (any, error) { return r.UnreachableProviders(bg) }), int64(1), nil},
		{"failing classifications", []Step{N(`WHERE ai_status = 'failed'`, 1)},
			admin(func(r AdminInsightsRepository) (any, error) { return r.FailingClassifications(bg) }), int64(1), nil},
		{"chats completed since", []Step{N(`WHERE completed_at >= $1`, 4).With(since)},
			admin(func(r AdminInsightsRepository) (any, error) { return r.ChatsCompletedSince(bg, since) }), int64(4), nil},
		{"ICAP mix, a chat without a level under the empty key", []Step{Q(`SELECT effective_level AS level, count(*) AS n … GROUP BY "effective_level"`,
			Row{"level": "active", "n": 2}, Row{"level": nil, "n": 1})},
			admin(func(r AdminInsightsRepository) (any, error) { return r.ICAPLevelsSince(bg, since) }), map[model.ICAPLevel]int64{model.ICAPActive: 2, "": 1}, nil},
		{"recent job runs", []Step{Q(`row_number() OVER (PARTITION BY job_name … ORDER BY job_name, started_at DESC`,
			Row{"job_name": "a", "status": "failed"}, Row{"job_name": "a", "status": "succeeded"}).With("succeeded", "failed", 3, "succeeded", "failed", since)},
			admin(func(r AdminInsightsRepository) (any, error) { return r.RecentJobRuns(bg, since, 3) }), map[string][]string{"a": {"failed", "succeeded"}}, nil},
		{"attempts submitted since", []Step{N(`a.submitted_at >= $1`, 5).With(since)},
			admin(func(r AdminInsightsRepository) (any, error) { return r.AttemptsSubmittedSince(bg, since) }), int64(5), nil},
		{"average score", []Step{Q(`avg(round((a.mc_score + a.essay_score) * 100.0`, Row{"avg": 80.0, "n": 3})},
			admin(func(r AdminInsightsRepository) (any, error) {
				avg, n, err := r.LiteracyAverage(bg)
				return []any{avg, n}, err
			}), []any{ptr(80.0), int64(3)}, nil},
		{"recent attempts", []Step{Q(`ORDER BY a.submitted_at DESC, a.id LIMIT $1`, Row{"attempt_id": u1, "mc_score": 3})},
			admin(func(r AdminInsightsRepository) (any, error) { return r.RecentAttempts(bg, 5) }), []AdminAttemptRow{{AttemptID: u1, MCScore: 3}}, nil},
		{"class names per student", []Step{Q(`WHERE e.student_id IN ($1) ORDER BY c.name`, Row{"student_id": u2, "name": "7A"})},
			admin(func(r AdminInsightsRepository) (any, error) { return r.ClassNames(bg, []uuid.UUID{u2}) }), map[uuid.UUID][]string{u2: {"7A"}}, nil},
		{"class names of nobody", nil,
			admin(func(r AdminInsightsRepository) (any, error) { return r.ClassNames(bg, nil) }), map[uuid.UUID][]string{}, nil},
		{"a student without an attempt", []Step{Q(`FROM "literacy_attempts" WHERE student_id = $1`)},
			admin(func(r AdminInsightsRepository) (any, error) { a, err := r.UserAttempt(bg, u2); return a == nil, err }), true, nil},
		{"a student's chats", []Step{Q(`WHERE s.student_id = $1 ORDER BY s.updated_at DESC, s.id LIMIT $2`, Row{"session_id": u1, "messages": 2})},
			admin(func(r AdminInsightsRepository) (any, error) { return r.UserChats(bg, u2, 5) }), []UserChatRow{{SessionID: u1, Messages: 2}}, nil},
		{"role data", []Step{N(`FROM "classes" WHERE owner_id = $1`, 1), N(`FROM "enrollments" WHERE student_id = $1`, 2), N(`count(DISTINCT t.class_id)`, 3)},
			admin(func(r AdminInsightsRepository) (any, error) { return r.RoleData(bg, u2) }), RoleData{1, 2, 3}, nil},
	})
}
