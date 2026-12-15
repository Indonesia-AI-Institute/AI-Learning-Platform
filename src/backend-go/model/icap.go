package model

import "strings"

// ICAPLevel is a chat's level on the ICAP scale (PRD p.25), stored in
// lower case.
type ICAPLevel string

const (
	ICAPInteractive  ICAPLevel = "interactive"
	ICAPConstructive ICAPLevel = "constructive"
	ICAPActive       ICAPLevel = "active"
	ICAPPassive      ICAPLevel = "passive"
)

// ICAPLevels is every level, highest engagement first.
var ICAPLevels = []ICAPLevel{ICAPInteractive, ICAPConstructive, ICAPActive, ICAPPassive}

// ParseICAPLevel reads a level in any case ("Interactive", "ACTIVE").
func ParseICAPLevel(s string) (ICAPLevel, bool) {
	l := ICAPLevel(strings.ToLower(strings.TrimSpace(s)))
	for _, v := range ICAPLevels {
		if v == l {
			return l, true
		}
	}
	return "", false
}

// Rank orders levels by engagement: Interactive 4 down to Passive 1.
func (l ICAPLevel) Rank() int {
	for i, v := range ICAPLevels {
		if v == l {
			return len(ICAPLevels) - i
		}
	}
	return 0
}

// Label is the level as the screens and the PRD write it.
func (l ICAPLevel) Label() string {
	if l == "" {
		return ""
	}
	return strings.ToUpper(string(l[:1])) + string(l[1:])
}

// ICAPStatus is the AI classification's status (PRD p.27): pending while
// queued or running, ready on valid output, failed after retries.
type ICAPStatus string

const (
	ICAPPending ICAPStatus = "pending"
	ICAPReady   ICAPStatus = "ready"
	ICAPFailed  ICAPStatus = "failed"
)

// Shown is the status teachers see (PRD p.27): Failed is shown as Pending;
// the Admin sees failures on the Dashboard.
func (s ICAPStatus) Shown() string {
	if s == ICAPReady {
		return "Ready"
	}
	return "Pending"
}

// Classifier is who set the level shown (PRD p.29): Teacher once revised,
// else AI (a pending chat counts as AI, I-4).
func (c *ChatSession) Classifier() string {
	if c.TeacherLevel != nil {
		return "Teacher"
	}
	return "AI"
}

// ICAP job error codes stored in ai_error (never message text).
const (
	ICAPErrInvalidOutput = "invalid_output"
	ICAPErrProvider      = "provider_error"
	ICAPErrNoModel       = "no_model"
)
