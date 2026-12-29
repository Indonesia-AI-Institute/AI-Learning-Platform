package repository

import (
	"errors"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	. "github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

var errChange = errors.New("refused by the caller")

func TestLiteracyResults(t *testing.T) {
	results := func(f LiteracyResultFilter) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			rows, total, err := NewLiteracyRepository(db).Results(bg, f)
			if err != nil {
				return nil, err
			}
			return []any{views(rows, func(r LiteracyResultRow) string { return r.FullName + ": " + r.ReviewStatus() }), total}, nil
		}
	}
	steps := func(where string, row Row) []Step {
		return []Step{N(`SELECT count(*) FROM literacy_attempts AS a … `+where, 1), Q(`SELECT a.id AS attempt_id … `+where+` … ORDER BY a.submitted_at DESC, a.id`, row)}
	}
	tiles := func(s LiteracyScope) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) { return NewLiteracyRepository(db).Tiles(bg, s) }
	}
	inScope := func(s LiteracyScope) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) { return NewLiteracyRepository(db).InScope(bg, s, u2) }
	}
	var cases []repoCase
	for _, c := range []struct {
		status, where string
		row           Row
	}{
		{model.ReviewNeedsManual, `g.failed > 0`, Row{"full_name": "Ani", "failed": 1, "pending": 1}},
		{model.ReviewGrading, `g.failed = 0 AND g.pending > 0`, Row{"full_name": "Ani", "pending": 1, "revised": 1}},
		{model.ReviewRevised, `g.failed = 0 AND g.pending = 0 AND g.revised > 0`, Row{"full_name": "Ani", "revised": 1}},
		{model.ReviewAIGraded, `g.failed = 0 AND g.pending = 0 AND g.revised = 0`, Row{"full_name": "Ani"}},
	} {
		cases = append(cases, repoCase{"results with status " + c.status, steps(c.where, c.row),
			results(LiteracyResultFilter{Status: c.status, Limit: 10}), []any{[]string{"Ani: " + c.status}, int64(1)}, nil})
	}
	all := []any{[]string{"Ani: " + model.ReviewAIGraded}, int64(1)}
	runRepo(t, append(cases, []repoCase{
		{"results in a class", steps(`e.class_id = $2`, Row{"full_name": "Ani"}), results(LiteracyResultFilter{Scope: LiteracyScope{ClassID: &u4}, Limit: 10}), all, nil},
		{"results of an owner by name", steps(`c.owner_id = $2)) AND ((u.full_name ILIKE $3 OR u.id_number ILIKE $4))`, Row{"full_name": "Ani"}),
			results(LiteracyResultFilter{Scope: LiteracyScope{OwnerID: &u3}, Search: "an", Limit: 10}), all, nil},
		{"tiles for everyone", []Step{N(`a.status = $1`, 5), N(`g.failed > 0 OR g.pending > 0`, 2), N(`FROM users AS u WHERE u.role = $1`, 9)}, tiles(LiteracyScope{}), LiteracyTiles{5, 2, 9}, nil},
		{"tiles of a class", []Step{N(`e.class_id = $2`, 5), N(`e.class_id = $2`, 2), N(`FROM users AS u … e.class_id = $2`, 9)}, tiles(LiteracyScope{ClassID: &u4}), LiteracyTiles{5, 2, 9}, nil},
		{"tiles of an owner", []Step{N(`c.owner_id = $2`, 5), N(`c.owner_id = $2`, 2), N(`FROM users AS u … c.owner_id = $2`, 9)}, tiles(LiteracyScope{OwnerID: &u3}), LiteracyTiles{5, 2, 9}, nil},
		{"class options of an owner", []Step{Q(`FROM classes AS c … WHERE c.owner_id = $1 GROUP BY c.id, c.name ORDER BY c.name ASC`, Row{"id": u4, "name": "7A", "students": 3})},
			func(db *gorm.DB) (any, error) { return NewLiteracyRepository(db).ClassOptions(bg, &u3) }, []LiteracyClassOption{{u4, "7A", 3}}, nil},
		{"in a class", []Step{N(`e.student_id = $1 AND e.class_id = $2`, 1)}, inScope(LiteracyScope{ClassID: &u4}), true, nil},
		{"in no class of the owner", []Step{N(`JOIN classes c … c.owner_id = $2`, 0)}, inScope(LiteracyScope{OwnerID: &u3}), false, nil},
		{"everyone is in an open scope", nil, inScope(LiteracyScope{}), true, nil},
	}...))
}

func TestLiteracyGraders(t *testing.T) {
	set := func(ids ...uuid.UUID) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) { return nil, NewLiteracyRepository(db).SetGraders(bg, ids, u3) }
	}
	runRepo(t, []repoCase{
		{"is a grader", []Step{N(`FROM "literacy_graders" WHERE user_id = $1`, 1)},
			func(db *gorm.DB) (any, error) { return NewLiteracyRepository(db).IsGrader(bg, u1) }, true, nil},
		{"graders by name", []Step{Q(`FROM literacy_graders AS g … NOT u.is_deleted ORDER BY u.full_name ASC`, Row{"user_id": u1, "full_name": "Budi", "email": "b@x.id", "added_at": at})},
			func(db *gorm.DB) (any, error) { return NewLiteracyRepository(db).Graders(bg) }, []LiteracyGraderRow{{u1, "Budi", "b@x.id", at}}, nil},
		{"active teachers among ids", []Step{Q(`WHERE id IN ($1,$2) AND role = $3 AND status = $4 AND NOT is_deleted`, Row{"id": u1}).With(u1, u2, "TEACHER", "ACTIVE")},
			func(db *gorm.DB) (any, error) { return NewLiteracyRepository(db).Teachers(bg, []uuid.UUID{u1, u2}) }, map[uuid.UUID]bool{u1: true}, nil},
		{"teachers among nobody", nil, func(db *gorm.DB) (any, error) { return NewLiteracyRepository(db).Teachers(bg, nil) }, map[uuid.UUID]bool{}, nil},
		{"set the graders", Committed(X(`DELETE FROM "literacy_graders" WHERE user_id NOT IN ($1)`, 1).With(u1), X(`INSERT INTO "literacy_graders" … ON CONFLICT DO NOTHING`, 1)), set(u1), nil, nil},
		{"clear the graders", Committed(X(`DELETE FROM "literacy_graders" WHERE 1 = 1`, 1)), set(), nil, nil},
	})
}

func TestLiteracyAttemptDetail(t *testing.T) {
	attempt := Q(`FROM "literacy_attempts" WHERE id = $1`, Row{"id": u1, "student_id": u2})
	student := Q(`FROM "users" WHERE id = $1`, Row{"id": u2, "full_name": "Ani"})
	classes := Q(`SELECT "c"."name" FROM enrollments AS e`, Row{"name": "7A"})
	answers := func(by any) Step {
		return Q(`FROM "literacy_answers" WHERE attempt_id = $1 ORDER BY position ASC`, Row{"id": u3, "revised_by": by})
	}
	read := func(db *gorm.DB) (any, error) {
		d, err := NewLiteracyRepository(db).Attempt(bg, u1)
		if d == nil {
			return nil, err
		}
		return []any{d.Student.FullName, d.ClassNames, len(d.Answers), d.RevisedName}, err
	}
	runRepo(t, []repoCase{
		{"with a revised essay", []Step{attempt, student, classes, answers(u4), Q(`FROM "users" WHERE id IN ($1)`, Row{"id": u4, "full_name": "Budi"})}, read,
			[]any{"Ani", []string{"7A"}, 1, map[uuid.UUID]string{u4: "Budi"}}, nil},
		{"nothing revised", []Step{attempt, student, classes, answers(nil)}, read, []any{"Ani", []string{"7A"}, 1, map[uuid.UUID]string{}}, nil},
		{"no such attempt", []Step{Q(`FROM "literacy_attempts"`)}, read, nil, nil},
		{"its student is gone", []Step{attempt, Q(`FROM "users"`)}, read, nil, nil},
	})
}

func TestUpdateAnswer(t *testing.T) {
	lock := func(r ...Row) Step { return Q(`FROM "literacy_attempts" WHERE id = $1 LIMIT $2 FOR UPDATE`, r...) }
	open, final := Row{"id": u1}, Row{"id": u1, "is_final": true, "final_at": at}
	answers := Q(`FROM "literacy_answers" WHERE attempt_id = $1 ORDER BY position ASC`,
		Row{"id": u2, "q_type": model.LiteracyMCQ, "q_max_score": 1, "auto_score": 1}, Row{"id": u3, "q_type": model.LiteracyEssay, "q_max_score": 10})
	const score = `UPDATE "literacy_attempts" SET "essay_max"=$1,"essay_score"=$2,"final_at"=$3,"is_final"=$4,"mc_max"=$5,"mc_score"=$6`
	update := X(`UPDATE "literacy_answers"`, 1)
	call := func(answer uuid.UUID, change func(ans *model.LiteracyAnswer) error) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			// The grade_essay job saves through the same method (WP-7).
			return nil, NewEssayRepository(db).Save(bg, u1, answer, func(_ *model.LiteracyAttempt, ans *model.LiteracyAnswer) error { return change(ans) })
		}
	}
	grade := func(ans *model.LiteracyAnswer) error {
		ans.GradingStatus, ans.AIScore = ptr(model.EssayAIGraded), ptr(8)
		return nil
	}
	fail := func(ans *model.LiteracyAnswer) error { ans.GradingStatus = ptr(model.EssayFailed); return nil }
	refuse := func(*model.LiteracyAnswer) error { return errChange }
	runRepo(t, []repoCase{
		{"the last essay makes the score final", Committed(lock(open), answers, update, X(score, 1).With(10, 8, Any, true, 1, 1, Any, u1)), call(u3, grade), nil, nil},
		{"a final score keeps when it became final", Committed(lock(final), answers, update, X(score, 1).With(10, 8, at, true, 1, 1, Any, u1)), call(u3, grade), nil, nil},
		{"a failed essay is not final (D-014)", Committed(lock(final), answers, update, X(score, 1).With(10, 0, nil, false, 1, 1, Any, u1)), call(u3, fail), nil, nil},
		{"no such attempt", Undone(lock()), call(u3, grade), nil, ErrAttemptNotFound},
		{"no such answer", Undone(lock(open), answers), call(u4, grade), nil, ErrAnswerNotFound},
		{"the caller refuses", Undone(lock(open), answers), call(u3, refuse), nil, errChange},
	})
}

func TestEssayRepository(t *testing.T) {
	answer, attempt := Q(`FROM "literacy_answers" WHERE id = $1`, Row{"id": u3, "attempt_id": u1}), Q(`FROM "literacy_attempts" WHERE id = $1`, Row{"id": u1})
	source := func(db *gorm.DB) (any, error) {
		s, err := NewEssayRepository(db).Source(bg, u3)
		if s == nil {
			return nil, err
		}
		return []uuid.UUID{s.Attempt.ID, s.Answer.ID}, err
	}
	runRepo(t, []repoCase{
		{"source", []Step{answer, attempt}, source, []uuid.UUID{u1, u3}, nil},
		{"source of a missing answer", []Step{Q(`FROM "literacy_answers"`)}, source, nil, nil},
		{"source without its attempt", []Step{answer, Q(`FROM "literacy_attempts"`)}, source, nil, nil},
		{"mark queued", Committed(X(`UPDATE "literacy_answers" SET "ai_queued_at"=$1 WHERE id IN ($2)`, 1).With(at, u3)),
			func(db *gorm.DB) (any, error) {
				return nil, NewEssayRepository(db).MarkQueued(bg, []uuid.UUID{u3}, at)
			}, nil, nil},
		{"mark nothing queued", nil,
			func(db *gorm.DB) (any, error) { return nil, NewEssayRepository(db).MarkQueued(bg, nil, at) }, nil, nil},
		{"stuck essays", []Step{Q(`x.ai_graded_at IS NULL) AND coalesce(x.ai_queued_at, a.submitted_at) < $5 ORDER BY a.submitted_at ASC, x.position ASC`, Row{"id": u3}).
			With("ESSAY", "SUBMITTED", "PENDING", "PENDING", at)},
			func(db *gorm.DB) (any, error) { return NewEssayRepository(db).Stuck(bg, at) }, []uuid.UUID{u3}, nil},
	})
}

func TestLiteracyBankRepository(t *testing.T) {
	question := Row{"id": u1, "number": 3, "title": "T"}
	list := func(f LiteracyQuestionFilter) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			rows, total, err := NewLiteracyBankRepository(db).ListQuestions(bg, f)
			if err != nil {
				return nil, err
			}
			return []any{views(rows, func(r LiteracyQuestionRow) int { return r.Number*10 + r.ImageCount }), total}, nil
		}
	}
	save := func(create bool, images ...uuid.UUID) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			q := &model.LiteracyQuestion{ID: u1}
			err := NewLiteracyBankRepository(db).SaveQuestion(bg, q, create, images)
			return q.Number, err
		}
	}
	reload := Q(`FROM "literacy_questions" WHERE id = $1`, question)
	usable := func(q *uuid.UUID, ids ...uuid.UUID) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) { return NewLiteracyBankRepository(db).UsableImages(bg, q, ids) }
	}
	page := func(where string) []Step {
		return []Step{N(`FROM literacy_questions AS q WHERE NOT q.is_deleted`+where, 1), Q(where+` … ORDER BY q.number DESC`, Row{"number": 3, "image_count": 2})}
	}
	cases := []repoCase{
		{"list", page(``), list(LiteracyQuestionFilter{Limit: 10}), []any{[]int{32}, int64(1)}, nil},
		{"list by type and search", page(` AND q.type = $1 AND (lower(q.title) LIKE $2 OR lower(q.prompt) LIKE $3 OR 'q-' || q.number LIKE $4)`),
			list(LiteracyQuestionFilter{Search: " Q-3 ", Type: model.LiteracyMCQ, Limit: 10}), []any{[]int{32}, int64(1)}, nil},
		{"count by type", []Step{Q(`SELECT type, count(*) AS n`, Row{"type": model.LiteracyMCQ, "n": 4}, Row{"type": model.LiteracyEssay, "n": 2})},
			func(db *gorm.DB) (any, error) {
				mcq, essay, err := NewLiteracyBankRepository(db).CountQuestions(bg)
				return []int64{mcq, essay}, err
			}, []int64{4, 2}, nil},
		{"get a live question", []Step{Q(`WHERE id = $1 AND NOT is_deleted`, question)},
			func(db *gorm.DB) (any, error) {
				q, err := NewLiteracyBankRepository(db).GetQuestion(bg, u1)
				return q != nil, err
			}, true, nil},
		{"save an edit", Committed(X(`UPDATE "literacy_questions" SET`, 1), reload), save(false), 3, nil},
		{"soft delete", Committed(X(`UPDATE "literacy_questions" SET "is_deleted"=$1,"updated_at"=$2 WHERE id = $3 AND NOT is_deleted`, 1).With(true, Any, u1)),
			func(db *gorm.DB) (any, error) { return NewLiteracyBankRepository(db).DeleteQuestion(bg, u1) }, true, nil},
		{"create an image", Committed(X(`INSERT INTO "literacy_images"`, 1)),
			func(db *gorm.DB) (any, error) {
				return nil, NewLiteracyBankRepository(db).CreateImage(bg, &model.LiteracyImage{ID: u1})
			}, nil, nil},
		{"get an image", []Step{Q(`FROM "literacy_images" WHERE id = $1`, Row{"id": u1})},
			func(db *gorm.DB) (any, error) {
				i, err := NewLiteracyBankRepository(db).GetImage(bg, u1)
				return i != nil, err
			}, true, nil},
		{"images usable by a new question", []Step{Q(`id IN ($1) AND question_id IS NULL`, Row{"id": u2})}, usable(nil, u2), map[uuid.UUID]bool{u2: true}, nil},
		{"images usable by its own question", []Step{Q(`(question_id IS NULL OR question_id = $2)`, Row{"id": u2})}, usable(&u1, u2), map[uuid.UUID]bool{u2: true}, nil},
		{"no images, no query", nil, usable(nil), map[uuid.UUID]bool{}, nil},
		{"delete unattached images", []Step{Q(`DELETE FROM literacy_images WHERE question_id IS NULL AND created_at < $1 RETURNING object_key`, Row{"object_key": "k"}).With(at)},
			func(db *gorm.DB) (any, error) { return NewLiteracyBankRepository(db).DeleteUnattachedImages(bg, at) }, []string{"k"}, nil},
		{"teachers with their classes", []Step{Q(`FROM users u WHERE u.role = $1 AND u.status = $2 AND NOT u.is_deleted ORDER BY u.full_name`,
			Row{"id": u1, "class_list": "7A\x1f7B"}, Row{"id": u2, "class_list": ""}).With("TEACHER", "ACTIVE")},
			func(db *gorm.DB) (any, error) {
				l, err := NewLiteracyBankRepository(db).Teachers(bg)
				return views(l, func(r LiteracyTeacherRow) []string { return r.Classes }), err
			}, [][]string{{"7A", "7B"}, {}}, nil},
		{"save, new, with an image", Committed(X(`INSERT INTO "literacy_questions"`, 1),
			X(`UPDATE "literacy_images" SET "question_id"=$1,"updated_at"=$2 WHERE id IN ($3) AND question_id IS NULL`, 1).With(u1, Any, u2), reload), save(true, u2), 3, nil},
	}
	runRepo(t, cases)
}

func TestLiteracyTestRepository(t *testing.T) {
	gate := func(db *gorm.DB) (any, error) { return NewLiteracyTestRepository(db).Gate(bg, u2) }
	settings := func(db *gorm.DB) (any, error) {
		s, err := NewLiteracyTestRepository(db).Settings(bg)
		if s == nil {
			return nil, err
		}
		return s.RequireLiteracyTest, err
	}
	was := func(on bool) Step {
		return Q(`SELECT "require_literacy_test" FROM "school_settings" WHERE id = 1 FOR UPDATE`, Row{"require_literacy_test": on})
	}
	set := func(db *gorm.DB) (any, error) {
		return nil, NewLiteracyTestRepository(db).SetRequireLiteracy(bg, true, u3)
	}
	save := X(`UPDATE "school_settings" SET "require_literacy_test"=$1`, 1)
	attempt := Q(`FROM "literacy_attempts" WHERE student_id = $1`, Row{"id": u1})
	answers := Q(`FROM "literacy_answers" WHERE attempt_id = $1 ORDER BY position ASC`, Row{"id": u3}, Row{"id": u4})
	mine := func(db *gorm.DB) (any, error) {
		a, l, err := NewLiteracyTestRepository(db).StudentAttempt(bg, u2)
		return []any{a != nil, len(l)}, err
	}
	create := func(answers ...model.LiteracyAnswer) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			return NewLiteracyTestRepository(db).CreateAttempt(bg, &model.LiteracyAttempt{ID: u1, StudentID: u2}, answers)
		}
	}
	insert := func(n int64) Step {
		return X(`INSERT INTO "literacy_attempts" … ON CONFLICT ("student_id") DO NOTHING`, n)
	}
	lock := func(r ...Row) Step {
		return Q(`FROM "literacy_attempts" WHERE student_id = $1 LIMIT $2 FOR UPDATE`, r...)
	}
	update := func(touched []int, err error) func(db *gorm.DB) (any, error) {
		return func(db *gorm.DB) (any, error) {
			return nil, NewLiteracyTestRepository(db).UpdateStudentAttempt(bg, u2, func(a *model.LiteracyAttempt, l []model.LiteracyAnswer) ([]int, error) {
				a.Status = model.AttemptSubmitted
				return touched, err
			})
		}
	}
	runRepo(t, []repoCase{
		{"gate", []Step{Q(`AS required … AS ready … AS submitted`, Row{"required": false, "ready": true, "submitted": true}).With(u2, "SUBMITTED")}, gate, model.LiteracyGate{Ready: true, Submitted: true}, nil},
		{"gate without a settings row is on", []Step{Q(`AS required`, Row{"required": nil, "ready": true, "submitted": false})}, gate, model.LiteracyGate{Required: true, Ready: true}, nil},
		{"settings", []Step{Q(`FROM "school_settings" WHERE id = 1`, Row{"id": 1, "require_literacy_test": false})}, settings, false, nil},
		{"settings without a row", []Step{Q(`FROM "school_settings" WHERE id = 1`)}, settings, true, nil},
		{"turning the test on is audited", Committed(was(false), save, X(`INSERT INTO settings_audit`, 1).With(Any, u3, model.AuditSettings, nil, "require_literacy_test")), set, nil, nil},
		{"no change, no audit", Committed(was(true), save), set, nil, nil},
		{"live questions", []Step{Q(`FROM "literacy_questions" WHERE NOT is_deleted ORDER BY number ASC`, Row{"id": u1})},
			func(db *gorm.DB) (any, error) {
				l, err := NewLiteracyTestRepository(db).LiveQuestions(bg)
				return len(l), err
			}, 1, nil},
		{"a student's attempt", []Step{attempt, answers}, mine, []any{true, 2}, nil},
		{"no attempt yet", []Step{Q(`FROM "literacy_attempts"`)}, mine, []any{false, 0}, nil},
		{"create with answers", Committed(insert(1), X(`INSERT INTO "literacy_answers"`, 1)), create(model.LiteracyAnswer{ID: u3}), true, nil},
		{"create without answers", Committed(insert(1)), create(), true, nil},
		{"one attempt per student (A-9)", Committed(insert(0)), create(model.LiteracyAnswer{ID: u3}), false, nil},
		{"save the touched answer only", Committed(lock(Row{"id": u1}), answers, X(`UPDATE "literacy_answers"`, 1).With(Any, Any, Any, Any, Any, u4),
			X(`UPDATE "literacy_attempts"`, 1)), update([]int{1}, nil), nil, nil},
		{"update without an attempt", Undone(lock()), update(nil, nil), nil, ErrNoAttempt},
		{"the caller refuses", Undone(lock(Row{"id": u1}), answers), update(nil, errChange), nil, errChange},
	})
}
