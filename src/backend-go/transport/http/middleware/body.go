package middleware

import (
	"errors"
	"io"
	"net/http"

	"github.com/labstack/echo/v4"

	"github.com/indonesia-ai-institute/ai-learning-platform/backend-go/utils"
)

const (
	bodyKey     = "body"
	maxBodySize = 10 << 20
)

// ParseBody decodes the request body for routes that take one. It runs
// before authentication because FastAPI parses the body first: malformed
// JSON is a 422 even for an anonymous caller.
func ParseBody(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		r := c.Request()
		raw, err := io.ReadAll(http.MaxBytesReader(c.Response(), r.Body, maxBodySize))
		if err != nil {
			var tooBig *http.MaxBytesError
			if errors.As(err, &tooBig) {
				return utils.NewHTTPError(http.StatusRequestEntityTooLarge, "Request body too large")
			}
			return utils.NewHTTPError(http.StatusBadRequest, "There was an error parsing the body")
		}
		body, err := utils.DecodeBody(r.Header.Get("Content-Type"), raw)
		if err != nil {
			return err
		}
		c.Set(bodyKey, parsedBody{body})
		return next(c)
	}
}

type parsedBody struct{ value any }

// Body is the decoded body: a JSON value, utils.Missing, or raw text for a
// non-JSON content type.
func Body(c echo.Context) any {
	if b, ok := c.Get(bodyKey).(parsedBody); ok {
		return b.value
	}
	return utils.Missing
}
