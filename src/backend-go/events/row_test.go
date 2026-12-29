package events

import (
	"reflect"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
)

// The row an event becomes: an unknown actor and absent properties are not
// written as empty text or null.
func TestRow(t *testing.T) {
	id, user := uuid.New(), uuid.New()
	at := time.Date(2026, 12, 18, 3, 0, 0, 0, time.UTC)
	student := "student"
	for _, c := range []struct {
		name string
		e    Event
		want model.AnalyticsEvent
	}{
		{"nobody signed in, no properties", Event{EventID: id, Name: UserLoginFailed, OccurredAt: at, Source: SourceAPI},
			model.AnalyticsEvent{EventID: id, Name: UserLoginFailed, OccurredAt: at, Source: SourceAPI, Properties: model.JSONObject{}}},
		{"a student's event", Event{EventID: id, Name: TaskCompleted, OccurredAt: at, UserID: &user, Role: student, Source: SourceAPI,
			Properties: Props{"prompts": 3}},
			model.AnalyticsEvent{EventID: id, Name: TaskCompleted, OccurredAt: at, UserID: &user, Role: &student, Source: SourceAPI,
				Properties: model.JSONObject{"prompts": 3}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.e.Row(); !reflect.DeepEqual(got, c.want) {
				t.Fatalf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestID(t *testing.T) {
	id := uuid.New()
	for _, c := range []struct {
		name string
		in   uuid.UUID
		none bool
	}{{"an ID", id, false}, {"the zero ID is none", uuid.Nil, true}} {
		t.Run(c.name, func(t *testing.T) {
			if got := ID(c.in); (got == nil) != c.none || (got != nil && *got != c.in) {
				t.Fatalf("got %v", got)
			}
		})
	}
}

// Both the Go values a service emits and what JSON makes of them.
func TestFits(t *testing.T) {
	for _, c := range []struct {
		name string
		kind Kind
		v    any
		want bool
	}{
		{"a bool", KindBool, true, true}, {"a bool as text", KindString, true, false},
		{"a small float", KindFloat, float32(1.5), true}, {"a small float as a count", KindInt, float32(1), false},
		{"a list", KindStrings, []string{"a"}, true}, {"a list as text", KindString, []string{"a"}, false},
		{"a decoded list as text", KindString, []any{"a"}, false},
		{"a value of another type", KindString, struct{}{}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := fits(c.kind, c.v); got != c.want {
				t.Fatalf("got %v", got)
			}
		})
	}
}
