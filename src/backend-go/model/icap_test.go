package model

import (
	"testing"
)

// PRD p.25: the four levels, read in any case, ranked by engagement.
func TestICAPLevel(t *testing.T) {
	for _, tc := range []struct {
		in        string
		want      ICAPLevel
		ok        bool
		rank      int
		wantLabel string
	}{
		{"Interactive", ICAPInteractive, true, 4, "Interactive"},
		{" CONSTRUCTIVE ", ICAPConstructive, true, 3, "Constructive"},
		{"active", ICAPActive, true, 2, "Active"},
		{"Passive", ICAPPassive, true, 1, "Passive"},
		{"Curious", "", false, 0, ""},
		{"", "", false, 0, ""},
	} {
		t.Run(tc.in, func(t *testing.T) {
			got, ok := ParseICAPLevel(tc.in)
			if got != tc.want || ok != tc.ok || got.Rank() != tc.rank || got.Label() != tc.wantLabel {
				t.Errorf("got %q %v rank %d label %q", got, ok, got.Rank(), got.Label())
			}
		})
	}
}

// PRD p.27, p.29: teachers see Failed as Pending; Teacher once revised,
// else AI (a pending chat counts as AI, I-4).
func TestICAPShownAndClassifier(t *testing.T) {
	l := ICAPActive
	for _, tc := range []struct {
		name           string
		chat           ChatSession
		wantShown      string
		wantClassifier string
	}{
		{"pending", ChatSession{AIStatus: ICAPPending}, "Pending", "AI"},
		{"failed shows Pending", ChatSession{AIStatus: ICAPFailed}, "Pending", "AI"},
		{"ready", ChatSession{AIStatus: ICAPReady, AILevel: &l}, "Ready", "AI"},
		{"revised while pending", ChatSession{AIStatus: ICAPPending, TeacherLevel: &l}, "Pending", "Teacher"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.chat.AIStatus.Shown(); got != tc.wantShown {
				t.Errorf("shown %q", got)
			}
			if got := tc.chat.Classifier(); got != tc.wantClassifier {
				t.Errorf("classifier %q", got)
			}
		})
	}
}
