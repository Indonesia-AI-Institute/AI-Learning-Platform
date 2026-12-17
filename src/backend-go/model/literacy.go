package model

import (
	"math"
	"time"

	"github.com/google/uuid"
)

// The literacy test (PRD p.7, p.16–17, A-7..A-9, AS-6). Each student takes
// it once; an answer keeps a snapshot of its question. Choices are scored
// on submit, essays by AI in the background, and a grader can revise an
// essay grade with a reason.

const (
	LiteracyMCQ   = "MCQ"
	LiteracyEssay = "ESSAY"

	AttemptInProgress = "IN_PROGRESS"
	AttemptSubmitted  = "SUBMITTED"
)

// Essay grading statuses (PRD p.17).
const (
	EssayPending  = "PENDING"
	EssayAIGraded = "AI_GRADED"
	EssayRevised  = "REVISED"
	EssayFailed   = "FAILED"
)

// Error codes of the grade_essay job (ai_error), as the ICAP job's.
const (
	EssayErrInvalidOutput = "invalid_output"
	EssayErrProvider      = "provider_error"
	EssayErrNoModel       = "no_model"
)

// EssayBlankFeedback is the AI feedback of a blank essay, graded 0 with no
// AI call (D-029 Q-2).
const EssayBlankFeedback = "No answer was given."

// Review statuses of an attempt, derived from its essays (D-013 = A: the
// PRD's statuses, not the design's "Reviewed").
const (
	ReviewNeedsManual = "needs_manual_grading"
	ReviewGrading     = "grading"
	ReviewRevised     = "revised"
	ReviewAIGraded    = "ai_graded"
)

type LiteracyGrader struct {
	UserID  uuid.UUID  `gorm:"type:uuid;primaryKey"`
	AddedBy *uuid.UUID `gorm:"type:uuid"`
	AddedAt time.Time
}

func (LiteracyGrader) TableName() string { return "literacy_graders" }

type LiteracyAttempt struct {
	ID          uuid.UUID `gorm:"type:uuid;primaryKey"`
	StudentID   uuid.UUID `gorm:"type:uuid"`
	StartedAt   time.Time
	DeadlineAt  *time.Time
	SubmittedAt *time.Time
	Status      string
	MCScore     int `gorm:"column:mc_score"`
	MCMax       int `gorm:"column:mc_max"`
	EssayScore  int
	EssayMax    int
	IsFinal     bool
	FinalAt     *time.Time
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (LiteracyAttempt) TableName() string { return "literacy_attempts" }

type LiteracyAnswer struct {
	ID              uuid.UUID `gorm:"type:uuid;primaryKey"`
	AttemptID       uuid.UUID `gorm:"type:uuid"`
	Position        int
	QuestionID      *uuid.UUID `gorm:"type:uuid"`
	QType           string     `gorm:"column:q_type"`
	QPrompt         string     `gorm:"column:q_prompt"`
	QOptions        *string    `gorm:"column:q_options;type:jsonb"`
	QCorrectIndex   *int       `gorm:"column:q_correct_index"`
	QRubric         *string    `gorm:"column:q_rubric"`
	QMaxScore       int        `gorm:"column:q_max_score"`
	ChosenIndex     *int
	EssayText       *string
	AutoScore       *int
	GradingStatus   *string
	AIScore         *int       `gorm:"column:ai_score"`
	AIFeedback      *string    `gorm:"column:ai_feedback"`
	AIPromptVersion *int       `gorm:"column:ai_prompt_version"`
	AIGradedAt      *time.Time `gorm:"column:ai_graded_at"`
	// The grade_essay job (WP-7, D-029): the model that graded it, when it
	// was queued, and an error code (EssayErr*), never message text.
	AIModel        *string    `gorm:"column:ai_model"`
	AIQueuedAt     *time.Time `gorm:"column:ai_queued_at"`
	AIError        *string    `gorm:"column:ai_error"`
	RevisedScore   *int
	RevisionReason *string
	RevisedBy      *uuid.UUID `gorm:"type:uuid"`
	RevisedAt      *time.Time
	CreatedAt      time.Time
	UpdatedAt      time.Time
}

func (LiteracyAnswer) TableName() string { return "literacy_answers" }

// Status is an essay's grading status, Pending when not set.
func (a *LiteracyAnswer) Status() string {
	if a.GradingStatus == nil {
		return EssayPending
	}
	return *a.GradingStatus
}

// EssayPoints is what an essay counts in the total: the revised score, or
// the AI score when there is no revision (PRD p.17). ok is false while the
// essay has neither (Pending, or Failed with no revision).
func (a *LiteracyAnswer) EssayPoints() (int, bool) {
	if a.RevisedScore != nil {
		return *a.RevisedScore, true
	}
	if a.AIScore != nil && a.Status() != EssayFailed && a.Status() != EssayPending {
		return *a.AIScore, true
	}
	return 0, false
}

// LiteracyScore is an attempt's points.
type LiteracyScore struct {
	MC, MCMax, Essay, EssayMax int
	// Final once no essay is Pending or Failed (flow 8).
	Final bool
}

// ScoreAnswers adds up an attempt (flow 8): choice scores plus each
// essay's counted points.
func ScoreAnswers(answers []LiteracyAnswer) LiteracyScore {
	s := LiteracyScore{Final: true}
	for i := range answers {
		a := &answers[i]
		if a.QType == LiteracyMCQ {
			s.MCMax += a.QMaxScore
			if a.AutoScore != nil {
				s.MC += *a.AutoScore
			}
			continue
		}
		s.EssayMax += a.QMaxScore
		if p, ok := a.EssayPoints(); ok {
			s.Essay += p
		} else {
			s.Final = false
		}
	}
	return s
}

// LiteracyPercent is the score as a whole percentage of the maximum, or
// nil when there is nothing to score.
func LiteracyPercent(points, max int) *int {
	if max <= 0 {
		return nil
	}
	p := int(math.Round(float64(points) * 100 / float64(max)))
	return &p
}

// ReviewStatus is an attempt's status from its essays' statuses: any Failed
// needs manual grading; else any Pending is still grading; else any Revised
// is revised; else AI graded (also when there are no essays).
func ReviewStatus(statuses []string) string {
	var pending, revised bool
	for _, st := range statuses {
		switch st {
		case EssayFailed:
			return ReviewNeedsManual
		case EssayPending:
			pending = true
		case EssayRevised:
			revised = true
		}
	}
	switch {
	case pending:
		return ReviewGrading
	case revised:
		return ReviewRevised
	}
	return ReviewAIGraded
}

// LiteracyQuestion is one question of the bank an admin authors (A-7).
// Options are a JSON array of strings (choices only); the rubric is for
// essays.
type LiteracyQuestion struct {
	ID           uuid.UUID `gorm:"type:uuid;primaryKey"`
	Number       int       `gorm:"->"`
	Title        string
	Type         string
	Prompt       string
	Options      *string `gorm:"type:jsonb"`
	CorrectIndex *int
	Rubric       *string
	MaxScore     int
	IsDeleted    bool
	CreatedBy    *uuid.UUID `gorm:"type:uuid"`
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

func (LiteracyQuestion) TableName() string { return "literacy_questions" }

// LiteracyImage is an image in a question's text (D-026 Q-4). It has no
// question until a save uses it; answer snapshots may still show it after
// its question changed, so it is never detached again.
type LiteracyImage struct {
	ID          uuid.UUID  `gorm:"type:uuid;primaryKey"`
	QuestionID  *uuid.UUID `gorm:"type:uuid"`
	ObjectKey   string
	ContentType string
	SizeBytes   int64
	UploadedBy  *uuid.UUID `gorm:"type:uuid"`
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

func (LiteracyImage) TableName() string { return "literacy_images" }

// SchoolSettings is the school's one settings row: the literacy gate
// (P-0, D-020 Q-1) and which connection and model each AI job uses (P-4,
// P-5, D-027).
type SchoolSettings struct {
	ID                  int16 `gorm:"primaryKey"`
	RequireLiteracyTest bool
	ChatConnectionID    *uuid.UUID `gorm:"type:uuid"`
	ChatModel           *string
	ChatTemperature     float64
	ChatMaxTokens       int
	ChatMultimodal      bool
	ICAPConnectionID    *uuid.UUID `gorm:"column:icap_connection_id;type:uuid"`
	ICAPModel           *string    `gorm:"column:icap_model"`
	EssayConnectionID   *uuid.UUID `gorm:"type:uuid"`
	EssayModel          *string
	// Web search and fetch (P-6, P-7, D-035). The keys are sealed with
	// ENCRYPTION_KEY like a connection's; the masks are what the screen shows.
	WebSearchEnabled  bool
	WebSearchProvider string
	WebSearchKeyEnc   []byte
	WebSearchKeyMask  *string
	WebSearchEngineID *string
	WebSearchURL      *string `gorm:"column:web_search_url"`
	WebSearchResults  int
	WebSearchSafe     bool
	WebSearchBlocked  TextArray `gorm:"type:text[]"`
	WebFetchEnabled   bool
	WebFetchMode      string
	WebFetchReader    string
	WebFetchKeyEnc    []byte
	WebFetchKeyMask   *string
	WebFetchTimeout   int
	WebFetchMaxMB     int `gorm:"column:web_fetch_max_mb"`
	WebFetchRobots    bool
	WebFetchAllowed   TextArray  `gorm:"type:text[]"`
	UpdatedBy         *uuid.UUID `gorm:"type:uuid"`
	CreatedAt         time.Time
	UpdatedAt         time.Time
}

func (SchoolSettings) TableName() string { return "school_settings" }

// LiteracyGate is what decides whether a student is held at the literacy
// test (PRD p.21–22, G-1..G-3, D-020 Q-2).
type LiteracyGate struct {
	// Required is the admin setting (P-0).
	Required bool
	// Ready is whether the bank has a question that is not deleted.
	Ready bool
	// Submitted is whether the student has submitted their attempt.
	Submitted bool
}

// Holds reports whether the student may use only the literacy test: the
// setting is on, there is a test to take, and they have not submitted it.
// Grading never matters (G-1).
func (g LiteracyGate) Holds() bool { return g.Required && g.Ready && !g.Submitted }
