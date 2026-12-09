package model

import "testing"

func ip(n int) *int       { return &n }
func sp(s string) *string { return &s }

func mcq(score, max int) LiteracyAnswer {
	return LiteracyAnswer{QType: LiteracyMCQ, QMaxScore: max, AutoScore: ip(score)}
}

func essay(status string, ai, revised *int) LiteracyAnswer {
	return LiteracyAnswer{QType: LiteracyEssay, QMaxScore: 5, GradingStatus: sp(status), AIScore: ai, RevisedScore: revised}
}

// Flow 8: choices and essays add up; the score is final once no essay is
// Pending or Failed; a revision replaces the AI score in the total.
func TestScoreAnswersFlow8(t *testing.T) {
	cases := []struct {
		name    string
		answers []LiteracyAnswer
		want    LiteracyScore
	}{
		{"all graded", []LiteracyAnswer{mcq(1, 1), mcq(0, 1), essay(EssayAIGraded, ip(3), nil)},
			LiteracyScore{MC: 1, MCMax: 2, Essay: 3, EssayMax: 5, Final: true}},
		{"revision replaces the AI score", []LiteracyAnswer{mcq(1, 1), essay(EssayRevised, ip(3), ip(5))},
			LiteracyScore{MC: 1, MCMax: 1, Essay: 5, EssayMax: 5, Final: true}},
		{"pending is not final", []LiteracyAnswer{mcq(1, 1), essay(EssayPending, nil, nil), essay(EssayAIGraded, ip(4), nil)},
			LiteracyScore{MC: 1, MCMax: 1, Essay: 4, EssayMax: 10, Final: false}},
		{"failed is not final", []LiteracyAnswer{essay(EssayFailed, nil, nil)},
			LiteracyScore{EssayMax: 5, Final: false}},
		{"failed then revised by a grader is final", []LiteracyAnswer{essay(EssayRevised, nil, ip(2))},
			LiteracyScore{Essay: 2, EssayMax: 5, Final: true}},
		{"no status yet counts as pending", []LiteracyAnswer{{QType: LiteracyEssay, QMaxScore: 5}},
			LiteracyScore{EssayMax: 5, Final: false}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ScoreAnswers(c.answers); got != c.want {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

// D-013 = A: the row status comes from the PRD's essay statuses.
func TestReviewStatusFromEssayStatuses(t *testing.T) {
	cases := []struct {
		name string
		in   []string
		want string
	}{
		{"no essays", nil, ReviewAIGraded},
		{"all AI graded", []string{EssayAIGraded, EssayAIGraded}, ReviewAIGraded},
		{"one revised", []string{EssayAIGraded, EssayRevised}, ReviewRevised},
		{"one pending", []string{EssayRevised, EssayPending}, ReviewGrading},
		{"failed wins", []string{EssayPending, EssayFailed}, ReviewNeedsManual},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ReviewStatus(c.in); got != c.want {
				t.Errorf("ReviewStatus(%v) = %s, want %s", c.in, got, c.want)
			}
		})
	}
}

func TestLiteracyPercent(t *testing.T) {
	for _, c := range []struct {
		name   string
		p, max int
		want   *int
	}{
		{"three quarters", 15, 20, ip(75)},
		{"rounds down", 1, 3, ip(33)},
		{"rounds up", 2, 3, ip(67)},
		{"zero", 0, 20, ip(0)},
		{"no maximum, no percentage", 3, 0, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := LiteracyPercent(c.p, c.max)
			if (got == nil) != (c.want == nil) || got != nil && *got != *c.want {
				t.Errorf("LiteracyPercent(%d, %d) = %v, want %v", c.p, c.max, got, c.want)
			}
		})
	}
}
