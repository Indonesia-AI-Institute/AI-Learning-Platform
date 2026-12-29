package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/dbtest"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

const (
	liveQuestions = `FROM "literacy_questions" WHERE NOT is_deleted`
	attemptOf     = `FROM "literacy_attempts" WHERE student_id = $1`
	attemptByID   = `FROM "literacy_attempts" WHERE id = $1`
	answersOf     = `FROM "literacy_answers" WHERE attempt_id = $1`
)

var (
	openAttempt      = row{"id": idAttempt, "student_id": idStudent, "status": model.AttemptInProgress, "started_at": clock}
	submittedAttempt = row{"id": idAttempt, "student_id": idStudent, "status": model.AttemptSubmitted, "submitted_at": clock}
	essayRow         = row{"id": idAnswer, "attempt_id": idAttempt, "position": 1, "q_type": model.LiteracyEssay, "q_max_score": 10,
		"essay_text": "Because.", "ai_score": 6, "revised_score": 7, "grading_status": model.EssayRevised}
	bankRow = row{"id": idQuestion, "number": 1, "title": "Why", "type": model.LiteracyEssay, "prompt": "<p>Why?</p>", "max_score": 10}
)

// The student's test, its settings and the results a teacher reads.
func TestLiteracyDatabaseFailures(t *testing.T) {
	mine := []step{q(attemptOf, openAttempt), q(answersOf, essayRow)}
	graded := []step{q(attemptByID, submittedAttempt), q(userByID, row{"id": idStudent, "full_name": "Ani"}), q(answersOf, essayRow),
		n(`FROM "literacy_graders"`, 1), n(`JOIN classes c`, 1)}
	fresh := []step{q(attemptOf).Once(), q(attemptOf, openAttempt), q(liveQuestions, bankRow), x(`INSERT INTO "literacy_attempts"`, 1)}
	class := q(`FROM classes AS c`, row{"id": idClass, "name": "7A", "students": 3})
	sweep(t, []dbCase{
		{"gate", nil, func(r *rig) error { return only(r.test.Gated(bg, ani)) }, nil},
		{"settings", nil, func(r *rig) error { return only(r.test.Settings(bg)) }, nil},
		{"turn the test on", nil, func(r *rig) error { return only(r.test.SetRequire(bg, admin, true)) }, nil},
		{"the test before it starts", nil, func(r *rig) error { return only(r.test.Test(bg, ani)) }, nil},
		{"start", fresh, func(r *rig) error { return only(r.test.Start(bg, ani)) }, nil},
		{"save an answer", mine, func(r *rig) error { return r.test.Save(bg, ani, 1, TestAnswer{EssayText: ptr("x")}) }, nil},
		{"submit", mine, func(r *rig) error { return only(r.test.Submit(bg, ani)) }, nil},

		{"results of a grader", []step{n(`FROM "literacy_graders"`, 1), class}, func(r *rig) error {
			return only(r.literacy.Results(bg, budi, LiteracyResultsQuery{Class: idClass.String(), Limit: 10}))
		}, nil},
		{"an attempt for a grader", graded, func(r *rig) error { return only2(r.literacy.View(bg, budi, idAttempt)) }, nil},
		{"an attempt for its teacher", append([]step{n(`FROM "literacy_graders"`, 0)}, graded...),
			func(r *rig) error { return only2(r.literacy.View(bg, budi, idAttempt)) }, nil},
		{"revise", graded, func(r *rig) error {
			return only(r.literacy.Revise(bg, budi, idAttempt, idAnswer, 8, "A better reading of it."))
		}, nil},
		{"restore the AI grade", graded, func(r *rig) error { return only(r.literacy.Restore(bg, budi, idAttempt, idAnswer)) }, nil},
		{"graders", nil, func(r *rig) error { return only(r.literacy.Graders(bg)) }, nil},
		{"set graders", []step{q(`FROM "users" WHERE id IN`, row{"id": idTeacher})},
			func(r *rig) error { return only(r.literacy.SetGraders(bg, admin, []uuid.UUID{idTeacher, idTeacher})) }, nil},
	})
	refuse(t, []refusal{
		{"a class that is not theirs", []step{class}, func(r *rig) error {
			return only(r.literacy.Results(bg, budi, LiteracyResultsQuery{Class: idOther.String()}))
		}, valueIs(msgNoClass)},
		{"a class that is no ID", []step{class}, func(r *rig) error {
			return only(r.literacy.Results(bg, budi, LiteracyResultsQuery{Class: "7A"}))
		}, valueIs(msgNoClass)},
		{"a missing attempt for a teacher", nil, func(r *rig) error { return only2(r.literacy.View(bg, budi, idAttempt)) }, valueIs(msgNoAttempt)},
		{"a student reads results", nil, func(r *rig) error { return only2(r.literacy.View(bg, ani, idAttempt)) }, deniedIs(MsgNoAccess)},
		{"revise a missing attempt", nil, func(r *rig) error {
			return only(r.literacy.Revise(bg, admin, idAttempt, idAnswer, 8, "A better reading of it."))
		}, valueIs(msgNoAttempt)},
		{"revise a missing answer", graded, func(r *rig) error {
			return only(r.literacy.Revise(bg, admin, idAttempt, idOther, 8, "A better reading of it."))
		}, valueIs(msgNoAnswer)},
		{"a teacher who is no grader restores", nil, func(r *rig) error { return only(r.literacy.Restore(bg, budi, idAttempt, idAnswer)) }, deniedIs(msgNotGrader)},
	})
}

// The question bank and its images.
func TestLiteracyBankDatabaseFailures(t *testing.T) {
	live := q(`FROM "literacy_questions" WHERE id = $1`, bankRow)
	image := q(`FROM "literacy_images" WHERE id = $1`, row{"id": idImage, "object_key": "k", "content_type": "image/png"})
	in := QuestionInput{Title: "Why", Type: model.LiteracyEssay, Prompt: "<p>Why?</p>", Rubric: ptr("Be fair."), MaxScore: 10}
	upload := func(r *rig) error {
		return only(r.bank.UploadImage(bg, admin, int64(len(pngBytes)), reader(pngBytes)))
	}
	open := func(prepare func(r *rig)) func(r *rig) error {
		return func(r *rig) error {
			_ = r.store.Put(bg, "k", reader(pngBytes), int64(len(pngBytes)), "image/png")
			prepare(r)
			return only2(r.bank.OpenImage(bg, idImage))
		}
	}
	asIs := func(*rig) {}
	sweep(t, []dbCase{
		{"list", nil, func(r *rig) error { return only(r.bank.List(bg, repository.LiteracyQuestionFilter{Limit: 10})) }, nil},
		{"get", []step{live}, func(r *rig) error { return only(r.bank.Get(bg, idQuestion)) }, nil},
		{"create", []step{live, q(`SELECT "id" FROM "literacy_images"`, row{"id": idImage})}, func(r *rig) error {
			img := in
			img.Prompt = `<p>Look</p><img src="` + LiteracyImageURL(idImage) + `" alt="A leaf">`
			return only(r.bank.Create(bg, admin, img))
		}, nil},
		{"update", []step{live}, func(r *rig) error { return only(r.bank.Update(bg, idQuestion, in)) }, nil},
		{"delete", nil, func(r *rig) error { return r.bank.Delete(bg, idQuestion) }, nil},
		{"upload an image", nil, upload, nil},
		{"open an image", []step{image}, open(asIs), nil},
		{"sweep images", []step{q(`DELETE FROM literacy_images`, row{"object_key": "k"})}, func(r *rig) error { return only(r.bank.Sweep(bg)) }, nil},
		{"teachers", nil, func(r *rig) error { return only(r.bank.Teachers(bg)) }, nil},
	})
	bad := in
	bad.MaxScore = 0
	refuse(t, []refusal{
		{"a missing question", nil, func(r *rig) error { return only(r.bank.Get(bg, idQuestion)) }, valueIs(MsgNoQuestion)},
		{"update a missing question", nil, func(r *rig) error { return only(r.bank.Update(bg, idQuestion, in)) }, valueIs(MsgNoQuestion)},
		{"update into no points", []step{live}, func(r *rig) error { return only(r.bank.Update(bg, idQuestion, bad)) }, valueIs(MsgQuestionPoints)},
		{"delete a question twice", []step{x(`UPDATE "literacy_questions" SET "is_deleted"`, 0)},
			func(r *rig) error { return r.bank.Delete(bg, idQuestion) }, valueIs(MsgNoQuestion)},
		{"an empty image", nil, func(r *rig) error { return only(r.bank.UploadImage(bg, admin, 0, reader(nil))) }, valueIs(MsgLiteracyImage)},
		{"upload while storage is down", nil, func(r *rig) error { r.store.FailPut = errStorage; return upload(r) }, errIs(errStorage)},
		{"a missing image", nil, open(asIs), valueIs(msgNoImage)},
		{"an image whose object is gone", []step{image}, open(func(r *rig) { _ = r.store.Memory.Delete(bg, "k") }), valueIs(msgNoImage)},
		{"an image while storage is down", []step{image}, open(func(r *rig) { r.store.getErr = errStorage }), errIs(errStorage)},
	})
}

// Which messages the handlers answer as a 422 under a field.
func TestInputErrorMessages(t *testing.T) {
	for _, c := range []struct {
		name string
		is   func(string) bool
		msg  string
		want bool
	}{
		{"a revision's reason", IsRevisionInputError, MsgRevisionReason, true},
		{"a revision's score", IsRevisionInputError, MsgRevisionScore(10), true},
		{"a grader who is no teacher", IsRevisionInputError, MsgNotTeacher, true},
		{"a missing attempt", IsRevisionInputError, msgNoAttempt, false},
		{"a choice", IsTestInputError, MsgChooseAnswer, true},
		{"a long essay", IsTestInputError, MsgEssayTooLong, true},
		{"the wrong answer type", IsTestInputError, MsgAnswerType, true},
		{"a test taken", IsTestInputError, MsgAlreadyTaken, false},
		{"a chat image's size", func(m string) bool { return IsChatImageRefusal(valueErr(m)) }, MsgChatImageSize, true},
		{"a missing chat", func(m string) bool { return IsChatImageRefusal(valueErr(m)) }, MsgNoChat, false},
		{"another error", func(m string) bool { return IsChatImageRefusal(errors.New(m)) }, MsgChatImageSize, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.is(c.msg); got != c.want {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}

// The grading and classification jobs and their sweeps.
func TestJobDatabaseFailures(t *testing.T) {
	const blank, essay = "", "Because leaves need light."
	answer := func(text string) []step {
		r := row{"id": idAnswer, "attempt_id": idAttempt, "position": 1, "q_type": model.LiteracyEssay, "q_max_score": 10,
			"essay_text": text, "grading_status": model.EssayPending}
		return []step{q(`FROM "literacy_answers" WHERE id = $1`, r), q(attemptByID, submittedAttempt), q(answersOf, r)}
	}
	chat := func(status model.ICAPStatus) []step {
		return []step{q(chatByID, plus(plus(doneRow, "ai_status", status), "ai_queued_at", clock)), q(taskByID, taskRow),
			q(`FROM "chat_histories"`, row{"id": idMessage, "role": model.MessageRoleUser, "content": "Why?", "created_at": clock})}
	}
	grade := func(targets error, reply string, last bool) func(r *rig, db *repositories) error {
		return func(r *rig, db *repositories) error {
			m := &fakeModel{replies: []string{reply}}
			s := NewEssayGradingService(db.essays, essayTargets(targets), m.call)
			return s.Grade(bg, idAnswer, last)
		}
	}
	classify := func(reply string, last bool) func(r *rig, db *repositories) error {
		return func(r *rig, db *repositories) error {
			m := &fakeModel{replies: []string{reply}}
			return NewICAPService(db.icap, icapTargets(nil), m.call).Classify(bg, idChat, last)
		}
	}
	const good = `{"score": 8, "feedback": "Clear."}`
	for _, c := range []struct {
		name  string
		steps []step
		call  func(r *rig, db *repositories) error
	}{
		{"grade a blank essay", answer(blank), grade(nil, good, false)},
		{"grade an essay", answer(essay), grade(nil, good, false)},
		{"give an essay up", answer(essay), grade(nil, "no json", true)},
		{"queue essays", nil, func(_ *rig, db *repositories) error {
			return NewEssayQueue(db.essays, &recordingQueue{}, queue.SourceAPI).QueueEssays(bg, []uuid.UUID{idAnswer})
		}},
		{"stuck essays", []step{q(`FROM literacy_answers AS x`, row{"id": idAnswer})}, func(_ *rig, db *repositories) error {
			return only(NewEssayQueue(db.essays, &recordingQueue{}, queue.SourceScheduler).Due(bg, clock))
		}},
		{"classify a chat", chat(model.ICAPPending), classify(validReply, false)},
		{"classify a failed chat again", chat(model.ICAPFailed), classify(validReply, false)},
		{"give a chat up", chat(model.ICAPPending), classify("no json", true)},
		{"queue a chat", nil, func(_ *rig, db *repositories) error {
			return NewICAPQueue(db.icap, &recordingQueue{}, queue.SourceAPI).QueueChat(bg, idChat)
		}},
		{"stuck chats", nil, func(_ *rig, db *repositories) error {
			return only(NewICAPQueue(db.icap, &recordingQueue{}, queue.SourceScheduler).Due(bg, clock))
		}},
		{"re-queue failed chats", []step{q(`UPDATE chat_sessions SET ai_requeues = 0`, row{"id": idChat})}, func(_ *rig, db *repositories) error {
			got, err := NewICAPQueue(db.icap, &recordingQueue{}, queue.SourceAPI).RequeueFailed(bg)
			if err == nil && got != 1 {
				t.Errorf("queued %d", got)
			}
			return err
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dbtest.Sweep(t, c.steps, func(db *gormDB) error { return c.call(nil, newRepositories(db)) })
		})
	}
}

// A job keeps the outcome out of a row that was settled meanwhile, and a
// question may come without a text or a rubric.
func TestEssayJobEdges(t *testing.T) {
	settled := row{"id": idAnswer, "attempt_id": idAttempt, "q_type": model.LiteracyEssay, "q_max_score": 10, "essay_text": "x",
		"grading_status": model.EssayFailed}
	open := plus(settled, "grading_status", model.EssayPending)
	for _, c := range []struct {
		name, reply string
		last        bool
	}{
		{"graded", `{"score": 8, "feedback": "Clear."}`, false},
		{"failed", "no json", true},
	} {
		t.Run(c.name+" after it was settled", func(t *testing.T) {
			w := dbtest.NewWorld(q(`FROM "literacy_answers" WHERE id = $1`, open), q(attemptByID, submittedAttempt), q(answersOf, settled))
			m := &fakeModel{replies: []string{c.reply}}
			if err := NewEssayGradingService(newRepositories(w.DB).essays, essayTargets(nil), m.call).Grade(bg, idAnswer, c.last); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(m.calls[0][1].Content, "Question:\n(none)\n\nRubric:\n(none)") {
				t.Fatalf("message %q", m.calls[0][1].Content)
			}
		})
	}
	for _, c := range []struct {
		name string
		err  error
		want error
	}{
		{"the attempt is gone", repository.ErrAttemptNotFound, nil},
		{"the answer is gone", repository.ErrAnswerNotFound, nil},
		{"the database is down", errDB, errDB},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := ignoreGone(c.err); !errors.Is(got, c.want) {
				t.Fatalf("got %v, want %v", got, c.want)
			}
		})
	}
}
