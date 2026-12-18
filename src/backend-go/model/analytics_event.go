package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"time"

	"github.com/google/uuid"
)

// AnalyticsEvent is one analytics_events row (PRD p.35–38, WP-11, D-040).
// EventID comes from the producer, so a retried write counts once.
type AnalyticsEvent struct {
	EventID    uuid.UUID `gorm:"type:uuid;primaryKey"`
	Name       string
	OccurredAt time.Time
	UserID     *uuid.UUID `gorm:"type:uuid"`
	Role       *string
	ClassID    *uuid.UUID `gorm:"type:uuid"`
	TaskID     *uuid.UUID `gorm:"type:uuid"`
	SessionID  *uuid.UUID `gorm:"type:uuid"`
	Source     string
	Properties JSONObject `gorm:"type:jsonb"`
	InsertedAt time.Time  `gorm:"->"` // set by the database
}

func (AnalyticsEvent) TableName() string { return "analytics_events" }

// JSONObject is a jsonb object column; nil is stored as {}.
type JSONObject map[string]any

func (o JSONObject) Value() (driver.Value, error) {
	if o == nil {
		return "{}", nil
	}
	b, err := json.Marshal(o)
	return string(b), err
}

func (o *JSONObject) Scan(v any) error {
	switch b := v.(type) {
	case nil:
		*o = JSONObject{}
		return nil
	case []byte:
		return json.Unmarshal(b, o)
	case string:
		return json.Unmarshal([]byte(b), o)
	}
	return errors.New("json object: unsupported type")
}
