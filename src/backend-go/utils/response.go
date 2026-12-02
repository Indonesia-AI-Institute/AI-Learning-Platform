package utils

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/rs/zerolog/log"
)

// Responses follow the Python backend (FastAPI), not hexa-go's
// {"status","message","data"} envelope: the existing frontend reads plain
// objects on success and {"detail": ...} on error.

// HTTPError is FastAPI's HTTPException: it renders as {"detail": Detail}.
type HTTPError struct {
	Status int
	Detail any
}

func (e *HTTPError) Error() string {
	if s, ok := e.Detail.(string); ok {
		return s
	}
	return http.StatusText(e.Status)
}

func NewHTTPError(status int, detail any) *HTTPError {
	return &HTTPError{Status: status, Detail: detail}
}

// ErrorHandler renders every error a handler returns. Anything that is not
// an HTTPError, a ValidationError or an echo.HTTPError (unknown route,
// wrong method, body too large) is logged and answered with a generic 500,
// so internal error text never reaches the client.
func ErrorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}
	status, body := http.StatusInternalServerError, any(map[string]any{"detail": "Internal Server Error"})

	var httpErr *HTTPError
	var validationErr *ValidationError
	var echoErr *echo.HTTPError
	switch {
	case errors.As(err, &httpErr):
		status, body = httpErr.Status, map[string]any{"detail": httpErr.Detail}
	case errors.As(err, &validationErr):
		status, body = http.StatusUnprocessableEntity, map[string]any{"detail": validationErr.Errors}
	case errors.As(err, &echoErr):
		status = echoErr.Code
		msg, ok := echoErr.Message.(string)
		if !ok || msg == "" {
			msg = http.StatusText(status)
		}
		body = map[string]any{"detail": msg}
	default:
		log.Error().Err(err).Str("method", c.Request().Method).Str("path", c.Path()).Msg("unhandled error")
	}

	if c.Request().Method == http.MethodHead {
		c.Response().Header().Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
		_ = c.NoContent(status)
		return
	}
	if err := c.JSON(status, body); err != nil {
		log.Error().Err(err).Msg("failed to write error response")
	}
}

// JSONSerializer encodes like FastAPI's JSONResponse: no HTML escaping of
// <, > and &, which Go's encoder does by default.
type JSONSerializer struct{}

func (JSONSerializer) Serialize(c echo.Context, i any, indent string) error {
	b, err := MarshalJSON(i)
	if err != nil {
		return err
	}
	_, err = c.Response().Write(b)
	return err
}

// MarshalJSON is json.Marshal without HTML escaping or a trailing newline.
func MarshalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func (JSONSerializer) Deserialize(c echo.Context, i any) error {
	return json.NewDecoder(c.Request().Body).Decode(i)
}
