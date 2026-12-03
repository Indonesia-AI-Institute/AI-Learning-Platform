package middleware

import (
	"net/http"
	"slices"
	"strings"

	"github.com/labstack/echo/v4"
)

const (
	corsMethods = "DELETE, GET, HEAD, OPTIONS, PATCH, POST, PUT"
	plainText   = "text/plain; charset=utf-8"
)

// CORS reproduces Starlette's CORSMiddleware as the Python backend
// configures it: listed origins, credentials allowed, every method and
// every requested header.
func CORS(origins []string) echo.MiddlewareFunc {
	allowAll := slices.Contains(origins, "*")
	allowed := func(o string) bool { return allowAll || slices.Contains(origins, o) }
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			r := c.Request()
			origin := r.Header.Get("Origin")
			if origin == "" {
				return next(c)
			}
			h := c.Response().Header()
			if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
				h.Add("Vary", "Origin")
				var failures []string
				if allowed(origin) {
					h.Set("Access-Control-Allow-Origin", origin)
				} else {
					failures = append(failures, "origin")
				}
				h.Set("Access-Control-Allow-Methods", corsMethods)
				h.Set("Access-Control-Max-Age", "600")
				h.Set("Access-Control-Allow-Credentials", "true")
				if reqHeaders := r.Header.Get("Access-Control-Request-Headers"); reqHeaders != "" {
					h.Set("Access-Control-Allow-Headers", reqHeaders)
				}
				if !strings.Contains(corsMethods, r.Header.Get("Access-Control-Request-Method")) {
					failures = append(failures, "method")
				}
				if len(failures) > 0 {
					return c.Blob(http.StatusBadRequest, plainText, []byte("Disallowed CORS "+strings.Join(failures, ", ")))
				}
				return c.Blob(http.StatusOK, plainText, []byte("OK"))
			}
			h.Set("Access-Control-Allow-Credentials", "true")
			if allowed(origin) {
				h.Set("Access-Control-Allow-Origin", origin)
				h.Add("Vary", "Origin")
			}
			return next(c)
		}
	}
}
