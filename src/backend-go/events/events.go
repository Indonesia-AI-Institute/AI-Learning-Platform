// Package events records analytics events (PRD p.35–38, EVT; WP-11,
// D-040). A service calls Emit after an action succeeds; the event goes
// on the low-priority Redis queue and a worker writes it to
// analytics_events. Tracking never slows or fails the action: Emit
// returns at once, and an event that cannot be queued is logged by name
// and dropped.
//
// Not to be confused with service.AnalyticsService, the older per-session
// aggregates behind /analytics/*.
package events

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/rs/zerolog/log"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/model"
	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/queue"
)

// Sources (PRD p.36, SC-8).
const (
	SourceAPI       = "api"
	SourceWorker    = "worker"
	SourceScheduler = "scheduler"
)

// Props are an event's own fields, checked against Catalog.
type Props map[string]any

// Event is the envelope (PRD p.36). Empty IDs are omitted; the emitter
// fills EventID, OccurredAt, Source and the actor when they are unset.
type Event struct {
	EventID    uuid.UUID  `json:"event_id"`
	Name       string     `json:"name"`
	OccurredAt time.Time  `json:"occurred_at"`
	UserID     *uuid.UUID `json:"user_id,omitempty"`
	Role       string     `json:"role,omitempty"`
	ClassID    *uuid.UUID `json:"class_id,omitempty"`
	TaskID     *uuid.UUID `json:"task_id,omitempty"`
	SessionID  *uuid.UUID `json:"session_id,omitempty"`
	Source     string     `json:"source"`
	Properties Props      `json:"properties"`
	// Anonymous keeps the actor off an event whose user is unknown (a
	// failed sign-in with an unknown email).
	Anonymous bool `json:"-"`
}

// Row is the analytics_events row for e.
func (e Event) Row() model.AnalyticsEvent {
	props := e.Properties
	if props == nil {
		props = Props{}
	}
	return model.AnalyticsEvent{
		EventID: e.EventID, Name: e.Name, OccurredAt: e.OccurredAt, UserID: e.UserID, Role: nilIfEmpty(e.Role),
		ClassID: e.ClassID, TaskID: e.TaskID, SessionID: e.SessionID, Source: e.Source,
		Properties: model.JSONObject(props),
	}
}

func nilIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ID returns a pointer to id, or nil for the zero UUID.
func ID(id uuid.UUID) *uuid.UUID {
	if id == uuid.Nil {
		return nil
	}
	return &id
}

// Actor is who did the action: the signed-in user and their sign-in.
type Actor struct {
	UserID    uuid.UUID
	Role      string // admin, teacher, student
	SessionID *uuid.UUID
}

type actorKey struct{}
type sourceKey struct{}

// WithActor puts the signed-in user on ctx (the auth middleware does).
func WithActor(ctx context.Context, a Actor) context.Context {
	return context.WithValue(ctx, actorKey{}, a)
}

// ActorFrom is the actor WithActor put on ctx.
func ActorFrom(ctx context.Context) (Actor, bool) {
	a, ok := ctx.Value(actorKey{}).(Actor)
	return a, ok
}

// WithSource overrides the emitter's source for events emitted under ctx:
// the worker runs the ended-task check's jobs as the scheduler (SC-8).
func WithSource(ctx context.Context, source string) context.Context {
	return context.WithValue(ctx, sourceKey{}, source)
}

// ErrUnknownEvent and ErrBadProperty are why Validate refuses an event.
var (
	ErrUnknownEvent = errors.New("events: not in the catalog")
	ErrBadProperty  = errors.New("events: property not allowed")
)

// Validate checks e's name and properties against Catalog.
func Validate(e Event) error {
	allowed, ok := Catalog[e.Name]
	if !ok {
		return fmt.Errorf("%w: %q", ErrUnknownEvent, e.Name)
	}
	for k, v := range e.Properties {
		kind, ok := allowed[k]
		if !ok || !fits(kind, v) {
			return fmt.Errorf("%w: %s.%s", ErrBadProperty, e.Name, k)
		}
		if codes, ok := Codes[e.Name][k]; ok && !slices.Contains(codes, v.(string)) {
			return fmt.Errorf("%w: %s.%s value", ErrBadProperty, e.Name, k)
		}
	}
	return nil
}

// fits reports whether v may be a property of kind k. It takes both the
// Go values a service emits and the shapes JSON decodes them to in the
// worker (numbers as float64, lists as []any).
func fits(k Kind, v any) bool {
	switch x := v.(type) {
	case string:
		return k == KindString
	case bool:
		return k == KindBool
	case int, int32, int64:
		return k == KindInt
	case float32:
		return k == KindFloat
	case float64:
		return k == KindFloat || (k == KindInt && x == math.Trunc(x))
	case []string:
		return k == KindStrings
	case []any:
		if k != KindStrings {
			return false
		}
		for _, e := range x {
			if _, ok := e.(string); !ok {
				return false
			}
		}
		return true
	}
	return false
}

// Emitter records events. Emit never fails and never blocks the caller.
type Emitter interface {
	Emit(ctx context.Context, e Event)
}

// Hook gives a service an optional emitter: embed it, set it with
// SetEvents, call Emit. Without an emitter Emit does nothing, so tests and
// processes that record no events need no wiring.
type Hook struct{ emitter Emitter }

// SetEvents sets the emitter.
func (h *Hook) SetEvents(e Emitter) { h.emitter = e }

// Emit records e if an emitter is set.
func (h *Hook) Emit(ctx context.Context, e Event) {
	if h.emitter != nil {
		h.emitter.Emit(ctx, e)
	}
}

// QueueEmitter puts each event on the low queue as its own task, its ID
// derived from the event ID, so a retry or a duplicate counts once (D-040
// Q-3).
type QueueEmitter struct {
	q       queue.Enqueuer
	source  string
	now     func() time.Time
	timeout time.Duration
	// run starts the enqueue; a goroutine, so a slow or absent Redis never
	// holds the request. Tests make it synchronous.
	run func(func())
}

// NewQueueEmitter emits through q with source (api, worker or scheduler).
func NewQueueEmitter(q queue.Enqueuer, source string) *QueueEmitter {
	return &QueueEmitter{q: q, source: source, now: time.Now, timeout: 500 * time.Millisecond,
		run: func(f func()) { go f() }}
}

// Fill completes e's envelope from the emitter and ctx.
func (q *QueueEmitter) Fill(ctx context.Context, e Event) Event {
	if e.EventID == uuid.Nil {
		e.EventID = uuid.New()
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = q.now().UTC()
	}
	if e.Source == "" {
		e.Source = q.source
		if s, ok := ctx.Value(sourceKey{}).(string); ok && s != "" {
			e.Source = s
		}
	}
	if a, ok := ActorFrom(ctx); ok && !e.Anonymous {
		switch {
		case e.UserID == nil:
			e.UserID, e.Role, e.SessionID = ID(a.UserID), a.Role, a.SessionID
		case *e.UserID == a.UserID && e.SessionID == nil:
			e.SessionID = a.SessionID
		}
	}
	if e.Properties == nil {
		e.Properties = Props{}
	}
	return e
}

// Emit validates e, then enqueues it in the background. A refused or
// unqueued event is logged by name only, never with its properties.
func (q *QueueEmitter) Emit(ctx context.Context, e Event) {
	e = q.Fill(ctx, e)
	if err := Validate(e); err != nil {
		log.Warn().Err(err).Str("event", e.Name).Msg("analytics.event_dropped")
		return
	}
	q.run(func() {
		// The action has happened even if its request is gone (a student
		// who stops a reply cancels the request): do not inherit that.
		c, cancel := context.WithTimeout(context.WithoutCancel(ctx), q.timeout)
		defer cancel()
		err := q.q.Enqueue(c, queue.Task{
			Type: queue.TypeAnalyticsEvent, ID: "analytics_event:" + e.EventID.String(), Payload: e,
			Queue: queue.Low, Source: e.Source, Retention: 10 * time.Minute,
		})
		if err != nil && !errors.Is(err, queue.ErrAlreadyQueued) {
			log.Warn().Err(err).Str("event", e.Name).Msg("analytics.event_not_queued")
		}
	})
}
