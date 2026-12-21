package service

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/repository"
)

type fakeLiteracy struct {
	graders  map[uuid.UUID]bool
	teachers map[uuid.UUID]bool
	classes  []repository.LiteracyClassOption // every class
	owned    map[uuid.UUID]uuid.UUID          // class -> owner
	attempts map[uuid.UUID]*repository.LiteracyAttemptDetail

	// enrolled holds, per class owner, the students in their classes.
	enrolled map[uuid.UUID]map[uuid.UUID]bool

	lastScope repository.LiteracyScope
	setTo     []uuid.UUID
}

func newFakeLiteracy() *fakeLiteracy {
	return &fakeLiteracy{graders: map[uuid.UUID]bool{}, teachers: map[uuid.UUID]bool{},
		owned: map[uuid.UUID]uuid.UUID{}, attempts: map[uuid.UUID]*repository.LiteracyAttemptDetail{}}
}

func (f *fakeLiteracy) IsGrader(_ context.Context, id uuid.UUID) (bool, error) {
	return f.graders[id], nil
}
func (f *fakeLiteracy) Graders(context.Context) ([]repository.LiteracyGraderRow, error) {
	var out []repository.LiteracyGraderRow
	for id := range f.graders {
		out = append(out, repository.LiteracyGraderRow{UserID: id})
	}
	return out, nil
}
func (f *fakeLiteracy) Teachers(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	for _, id := range ids {
		if f.teachers[id] {
			out[id] = true
		}
	}
	return out, nil
}
func (f *fakeLiteracy) SetGraders(_ context.Context, ids []uuid.UUID, _ uuid.UUID) error {
	f.setTo = ids
	f.graders = map[uuid.UUID]bool{}
	for _, id := range ids {
		f.graders[id] = true
	}
	return nil
}
func (f *fakeLiteracy) Results(_ context.Context, fl repository.LiteracyResultFilter) ([]repository.LiteracyResultRow, int64, error) {
	f.lastScope = fl.Scope
	return nil, 0, nil
}
func (f *fakeLiteracy) Tiles(_ context.Context, s repository.LiteracyScope) (repository.LiteracyTiles, error) {
	return repository.LiteracyTiles{}, nil
}
func (f *fakeLiteracy) ClassOptions(_ context.Context, owner *uuid.UUID) ([]repository.LiteracyClassOption, error) {
	var out []repository.LiteracyClassOption
	for _, c := range f.classes {
		if owner == nil || f.owned[c.ID] == *owner {
			out = append(out, c)
		}
	}
	return out, nil
}
func (f *fakeLiteracy) InScope(_ context.Context, scope repository.LiteracyScope, student uuid.UUID) (bool, error) {
	if scope.OwnerID != nil {
		return f.enrolled[*scope.OwnerID][student], nil
	}
	return true, nil
}
func (f *fakeLiteracy) Attempt(_ context.Context, id uuid.UUID) (*repository.LiteracyAttemptDetail, error) {
	d, ok := f.attempts[id]
	if !ok {
		return nil, nil
	}
	return d, nil
}
func (f *fakeLiteracy) UpdateAnswer(_ context.Context, attemptID, answerID uuid.UUID,
	change func(a *model.LiteracyAttempt, ans *model.LiteracyAnswer) error) error {
	d, ok := f.attempts[attemptID]
	if !ok {
		return repository.ErrAttemptNotFound
	}
	for i := range d.Answers {
		if d.Answers[i].ID == answerID {
			// Like the transaction: a refused change leaves the row as it was.
			copyAns, copyAtt := d.Answers[i], d.Attempt
			if err := change(&copyAtt, &copyAns); err != nil {
				return err
			}
			d.Answers[i] = copyAns
			s := model.ScoreAnswers(d.Answers)
			d.Attempt.MCScore, d.Attempt.MCMax, d.Attempt.EssayScore, d.Attempt.EssayMax, d.Attempt.IsFinal =
				s.MC, s.MCMax, s.Essay, s.EssayMax, s.Final
			return nil
		}
	}
	return repository.ErrAnswerNotFound
}

func user(role model.UserRole) *model.User { return &model.User{ID: uuid.New(), Role: role} }

func iptr(n int) *int { return &n }

// seedAttempt adds a submitted attempt: one choice (right) and one essay
// with the given status and AI score.
func seedAttempt(f *fakeLiteracy, status string, ai *int) (attemptID, mcqID, essayID uuid.UUID) {
	attemptID, mcqID, essayID = uuid.New(), uuid.New(), uuid.New()
	answers := []model.LiteracyAnswer{
		{ID: mcqID, Position: 1, QType: model.LiteracyMCQ, QMaxScore: 1, AutoScore: iptr(1)},
		{ID: essayID, Position: 2, QType: model.LiteracyEssay, QMaxScore: 5, GradingStatus: strp(status), AIScore: ai},
	}
	s := model.ScoreAnswers(answers)
	f.attempts[attemptID] = &repository.LiteracyAttemptDetail{
		Attempt: model.LiteracyAttempt{ID: attemptID, Status: model.AttemptSubmitted,
			MCScore: s.MC, MCMax: s.MCMax, EssayScore: s.Essay, EssayMax: s.EssayMax, IsFinal: s.Final},
		Student: model.User{ID: uuid.New()}, Answers: answers,
	}
	f.attempts[attemptID].Attempt.StudentID = f.attempts[attemptID].Student.ID
	return
}

// PRD p.6: teachers grade only when assigned; admins always.
func TestLiteracyCanGrade(t *testing.T) {
	grader := user(model.RoleTeacher)
	for _, tc := range []struct {
		name string
		u    *model.User
		want bool
	}{
		{"assigned teacher", grader, true},
		{"other teacher", user(model.RoleTeacher), false},
		{"admin", user(model.RoleAdmin), true},
		{"student", user(model.RoleStudent), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeLiteracy()
			f.graders[grader.ID] = true
			if got, _ := NewLiteracyService(f).CanGrade(context.Background(), tc.u); got != tc.want {
				t.Errorf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// D-013 = A (2, 3): a non-grader sees only their own classes' students;
// graders and admins may see every student and pick any class.
func TestLiteracyResultsScope(t *testing.T) {
	teacher, grader, admin := user(model.RoleTeacher), user(model.RoleTeacher), user(model.RoleAdmin)
	mine, theirs := uuid.New(), uuid.New()
	idp := func(id uuid.UUID) *uuid.UUID { return &id }
	for _, tc := range []struct {
		name         string
		u            *model.User
		class        string
		wantErr      func(error) bool // nil: no error
		wantClass    string
		wantCanGrade bool
		wantOptions  int
		wantOwner    *uuid.UUID
		wantClassID  *uuid.UUID
	}{
		{"teacher default: own classes", teacher, "", nil, LiteracyScopeMine, false, 1, idp(teacher.ID), nil},
		{"teacher asks for all", teacher, LiteracyScopeAll, isPermission, "", false, 0, nil, nil},
		{"teacher asks for another's class", teacher, theirs.String(),
			func(err error) bool { return isValue(err, msgNoClass) }, "", false, 0, nil, nil},
		{"teacher picks own class (ownership checked first)", teacher, mine.String(), nil, mine.String(), false, 1, nil, idp(mine)},
		{"grader default: own classes", grader, "", nil, LiteracyScopeMine, true, 2, idp(grader.ID), nil},
		{"grader picks any class", grader, mine.String(), nil, mine.String(), true, 2, nil, idp(mine)},
		{"grader asks for all", grader, LiteracyScopeAll, nil, LiteracyScopeAll, true, 2, nil, nil},
		{"admin starts on every student", admin, "", nil, LiteracyScopeAll, true, 2, nil, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeLiteracy()
			f.graders[grader.ID] = true
			f.classes = []repository.LiteracyClassOption{{ID: mine, Name: "Mine"}, {ID: theirs, Name: "Theirs"}}
			f.owned[mine], f.owned[theirs] = teacher.ID, grader.ID
			res, err := NewLiteracyService(f).Results(context.Background(), tc.u, LiteracyResultsQuery{Class: tc.class})
			if tc.wantErr != nil {
				if !tc.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if res.Class != tc.wantClass || res.CanGrade != tc.wantCanGrade || len(res.Classes) != tc.wantOptions {
				t.Errorf("result: class %q, can grade %v, %d options", res.Class, res.CanGrade, len(res.Classes))
			}
			if !sameID(f.lastScope.OwnerID, tc.wantOwner) || !sameID(f.lastScope.ClassID, tc.wantClassID) {
				t.Errorf("scope: %+v", f.lastScope)
			}
		})
	}
}

func sameID(a, b *uuid.UUID) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

// AS-6: the attempt page is for graders and admins only, and only for a
// submitted attempt.
func TestLiteracyAttempt(t *testing.T) {
	for _, tc := range []struct {
		name       string
		u          *model.User
		unknown    bool
		inProgress bool
		wantErr    func(error) bool
	}{
		{"admin", user(model.RoleAdmin), false, false, nil},
		{"non-grader", user(model.RoleTeacher), false, false, isPermission},
		{"unknown attempt", user(model.RoleAdmin), true, false, func(err error) bool { return isValue(err, msgNoAttempt) }},
		{"in progress is not shown", user(model.RoleAdmin), false, true, func(err error) bool { return isValue(err, msgNoAttempt) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeLiteracy()
			id, _, _ := seedAttempt(f, model.EssayAIGraded, iptr(3))
			if tc.inProgress {
				f.attempts[id].Attempt.Status = model.AttemptInProgress
			}
			if tc.unknown {
				id = uuid.New()
			}
			_, err := NewLiteracyService(f).Attempt(context.Background(), tc.u, id)
			if tc.wantErr == nil && err != nil || tc.wantErr != nil && !tc.wantErr(err) {
				t.Errorf("err = %v", err)
			}
		})
	}
}

// PRD T-5, G-4, D-037 A (WP-13): the attempt page. Graders and admins
// read any attempt and may revise; a teacher who is not a grader reads,
// without revising, only a student in one of their own classes.
func TestLiteracyView(t *testing.T) {
	grader := user(model.RoleTeacher)
	own, other := user(model.RoleTeacher), user(model.RoleTeacher)
	for _, tc := range []struct {
		name       string
		u          *model.User
		ownStudent bool
		unknown    bool
		wantRevise bool
		wantErr    func(error) bool
	}{
		{"admin", user(model.RoleAdmin), false, false, true, nil},
		{"grader, any student", grader, false, false, true, nil},
		{"non-grader, student in own class", own, true, false, false, nil},
		{"non-grader, student of another class", other, false, false, false,
			func(err error) bool { pe, ok := err.(*PermissionError); return ok && pe.Msg == MsgNoAccess }},
		{"non-grader, unknown attempt", own, true, true, false, func(err error) bool { return isValue(err, msgNoAttempt) }},
		{"student", user(model.RoleStudent), false, false, false, isPermission},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeLiteracy()
			f.graders[grader.ID] = true
			id, _, _ := seedAttempt(f, model.EssayAIGraded, iptr(3))
			if tc.ownStudent {
				f.enrolled = map[uuid.UUID]map[uuid.UUID]bool{tc.u.ID: {f.attempts[id].Attempt.StudentID: true}}
			}
			if tc.unknown {
				id = uuid.New()
			}
			d, canRevise, err := NewLiteracyService(f).View(context.Background(), tc.u, id)
			if tc.wantErr != nil {
				if !tc.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil || d == nil || canRevise != tc.wantRevise {
				t.Fatalf("d %v, canRevise %v (want %v), err %v", d != nil, canRevise, tc.wantRevise, err)
			}
		})
	}
}

// PRD p.17: a revision needs a score from 0 to the maximum and a reason of
// 10 to 500 characters; it replaces the AI score in the total. A Failed
// essay ("Needs manual grading") is graded this way, which makes the
// score final: the grader has the final say.
func TestLiteracyRevise(t *testing.T) {
	const reason = "Gives two clear reasons."
	grader := user(model.RoleTeacher)
	for _, tc := range []struct {
		name      string
		u         *model.User
		essay     string // the essay's status before
		ai        *int
		answer    string // "essay", "mcq" or "unknown"
		score     int
		reason    string
		wantErr   func(error) bool
		wantEssay int
		wantFinal bool
	}{
		{"revised", grader, model.EssayAIGraded, iptr(3), "essay", 5, "  " + reason + "  ", nil, 5, true},
		{"zero", grader, model.EssayAIGraded, iptr(3), "essay", 0, reason, nil, 0, true},
		{"a failed essay graded by hand is final", user(model.RoleAdmin), model.EssayFailed, nil, "essay", 2, reason, nil, 2, true},
		{"non-grader", user(model.RoleTeacher), model.EssayAIGraded, iptr(3), "essay", 4, reason, isPermission, 0, false},
		{"short reason", grader, model.EssayAIGraded, iptr(3), "essay", 4, " too short ",
			func(err error) bool { return isValue(err, MsgRevisionReason) }, 0, false},
		{"long reason", grader, model.EssayAIGraded, iptr(3), "essay", 4, strings.Repeat("x", 501),
			func(err error) bool { return isValue(err, MsgRevisionReason) }, 0, false},
		{"below zero", grader, model.EssayAIGraded, iptr(3), "essay", -1, reason,
			func(err error) bool { return isValue(err, MsgRevisionScore(5)) }, 0, false},
		{"above the maximum", grader, model.EssayAIGraded, iptr(3), "essay", 6, reason,
			func(err error) bool { return isValue(err, MsgRevisionScore(5)) }, 0, false},
		{"a choice", grader, model.EssayAIGraded, iptr(3), "mcq", 1, reason,
			func(err error) bool { return isValue(err, MsgNotEssay) }, 0, false},
		{"unknown answer", grader, model.EssayAIGraded, iptr(3), "unknown", 1, reason,
			func(err error) bool { return isValue(err, msgNoAnswer) }, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeLiteracy()
			f.graders[grader.ID] = true
			id, mcqID, essayID := seedAttempt(f, tc.essay, tc.ai)
			answer := map[string]uuid.UUID{"essay": essayID, "mcq": mcqID, "unknown": uuid.New()}[tc.answer]
			d, err := NewLiteracyService(f).Revise(context.Background(), tc.u, id, answer, tc.score, tc.reason)
			if tc.wantErr != nil {
				if !tc.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ans := d.Answers[1]
			if ans.Status() != model.EssayRevised || *ans.RevisedScore != tc.score || *ans.RevisionReason != strings.TrimSpace(tc.reason) ||
				*ans.RevisedBy != tc.u.ID || ans.RevisedAt == nil || !sameInt(ans.AIScore, tc.ai) {
				t.Errorf("revision not stored as expected: %+v", ans)
			}
			if d.Attempt.EssayScore != tc.wantEssay || d.Attempt.IsFinal != tc.wantFinal {
				t.Errorf("total must use the revised score: %+v", d.Attempt)
			}
		})
	}
}

func sameInt(a, b *int) bool { return a == nil && b == nil || a != nil && b != nil && *a == *b }

func TestLiteracyRestoreAIGrade(t *testing.T) {
	admin := user(model.RoleAdmin)
	for _, tc := range []struct {
		name      string
		essay     string
		ai        *int
		revise    bool // revise to 2 first
		wantErr   func(error) bool
		wantEssay int
	}{
		{"back to the AI score", model.EssayAIGraded, iptr(3), true, nil, 3},
		{"nothing revised", model.EssayAIGraded, iptr(3), false, isConflict, 0},
		// A failed essay revised by hand has no AI grade to go back to.
		{"no AI grade", model.EssayFailed, nil, true, isConflict, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeLiteracy()
			svc := NewLiteracyService(f)
			id, _, essayID := seedAttempt(f, tc.essay, tc.ai)
			if tc.revise {
				if _, err := svc.Revise(context.Background(), admin, id, essayID, 2, "Graded again by hand."); err != nil {
					t.Fatal(err)
				}
			}
			d, err := svc.Restore(context.Background(), admin, id, essayID)
			if tc.wantErr != nil {
				if !tc.wantErr(err) {
					t.Fatalf("err = %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ans := d.Answers[1]
			if ans.Status() != model.EssayAIGraded || ans.RevisedScore != nil || ans.RevisionReason != nil || ans.RevisedBy != nil {
				t.Errorf("revision not removed: %+v", ans)
			}
			if d.Attempt.EssayScore != tc.wantEssay {
				t.Errorf("essay score %d, want %d", d.Attempt.EssayScore, tc.wantEssay)
			}
		})
	}
}

// A-8: only active teachers become graders; repeats are ignored; an empty
// list removes every grader.
func TestLiteracySetGraders(t *testing.T) {
	t1, student := uuid.New(), uuid.New()
	for _, tc := range []struct {
		name    string
		ids     []uuid.UUID
		wantErr bool
		wantSet int
	}{
		{"one teacher", []uuid.UUID{t1}, false, 1},
		{"repeats ignored", []uuid.UUID{t1, t1}, false, 1},
		{"a student refused", []uuid.UUID{t1, student}, true, 0},
		{"empty removes all", nil, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFakeLiteracy()
			f.teachers[t1] = true
			f.graders[uuid.New()] = true // someone already assigned
			_, err := NewLiteracyService(f).SetGraders(context.Background(), user(model.RoleAdmin), tc.ids)
			if tc.wantErr {
				if !isValue(err, MsgNotTeacher) {
					t.Errorf("err = %v", err)
				}
				return
			}
			if err != nil || len(f.setTo) != tc.wantSet || len(f.graders) != tc.wantSet {
				t.Errorf("err %v, set %v, graders %v", err, f.setTo, f.graders)
			}
		})
	}
}
