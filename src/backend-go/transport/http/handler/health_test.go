package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v4"
)

// D-016 Q-5: with Redis down the API still answers, but is not ready.
func TestReadyReportsEachCheck(t *testing.T) {
	up := func(context.Context) error { return nil }
	down := func(context.Context) error { return errors.New("down") }
	for _, tc := range []struct {
		name   string
		checks []ReadyCheck
		code   int
		want   map[string]bool
	}{
		{"all up", []ReadyCheck{{"storage", up}, {"redis", up}}, http.StatusOK,
			map[string]bool{"api": true, "storage": true, "redis": true}},
		{"redis down", []ReadyCheck{{"storage", up}, {"redis", down}}, http.StatusServiceUnavailable,
			map[string]bool{"api": true, "storage": true, "redis": false}},
		{"no checks", nil, http.StatusOK, map[string]bool{"api": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/api/v1/health/ready", nil), rec)
			if err := NewHealthHandler(tc.checks...).Ready(c); err != nil {
				t.Fatal(err)
			}
			var body struct {
				Status string          `json:"status"`
				Checks map[string]bool `json:"checks"`
			}
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if rec.Code != tc.code || len(body.Checks) != len(tc.want) {
				t.Errorf("%s: %d %s", tc.name, rec.Code, rec.Body)
			}
			for k, v := range tc.want {
				if body.Checks[k] != v {
					t.Errorf("%s: checks[%s] = %v", tc.name, k, body.Checks[k])
				}
			}
		})
	}
}
