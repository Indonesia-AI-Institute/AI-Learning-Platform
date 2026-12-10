package model

import "testing"

func TestLeadingFailures(t *testing.T) {
	for _, tc := range []struct {
		name     string
		statuses []string
		want     int
	}{
		{"no runs", nil, 0},
		{"latest succeeded", []string{RunSucceeded, RunFailed, RunFailed}, 0},
		{"three failures", []string{RunFailed, RunFailed, RunFailed}, 3},
		{"a success ends the streak", []string{RunFailed, RunSucceeded, RunFailed}, 1},
		{"paused and running do not break it", []string{RunFailed, RunPaused, RunRunning, RunFailed, RunSucceeded}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := LeadingFailures(tc.statuses); got != tc.want {
				t.Errorf("LeadingFailures(%v) = %d, want %d", tc.statuses, got, tc.want)
			}
		})
	}
}
