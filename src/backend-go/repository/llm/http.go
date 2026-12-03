package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// maxRetries matches the default of the openai and anthropic Python SDKs,
// which the Python backend relied on.
const maxRetries = 2

func newHTTPClient(timeout time.Duration) *http.Client {
	return &http.Client{Transport: &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           (&net.Dialer{Timeout: timeout}).DialContext,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout,
		MaxIdleConnsPerHost:   16,
		IdleConnTimeout:       90 * time.Second,
	}}
}

func retryable(status int) bool {
	return status == http.StatusRequestTimeout || status == http.StatusConflict ||
		status == http.StatusTooManyRequests || status >= 500
}

// postJSON sends body to url, retrying connection errors and retryable
// statuses with the SDKs' backoff, and returns a 2xx response.
func postJSON(ctx context.Context, client *http.Client, provider, url string, headers map[string]string, body any) (*http.Response, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	var lastErr error
	for attempt := 0; ; attempt++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := client.Do(req)
		var wait time.Duration
		switch {
		case err != nil:
			lastErr = err
		case resp.StatusCode >= 200 && resp.StatusCode < 300:
			return resp, nil
		default:
			msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
			resp.Body.Close()
			lastErr = &APIError{Provider: provider, Status: resp.StatusCode, Body: strings.TrimSpace(string(msg))}
			if !retryable(resp.StatusCode) {
				return nil, lastErr
			}
			wait = retryAfter(resp.Header)
		}
		if attempt >= maxRetries || ctx.Err() != nil {
			return nil, lastErr
		}
		if wait == 0 {
			backoff := 0.5 * float64(int(1)<<attempt)
			wait = time.Duration(min(backoff, 8) * (1 - 0.25*rand.Float64()) * float64(time.Second))
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(wait):
		}
	}
}

func retryAfter(h http.Header) time.Duration {
	if s, err := strconv.ParseFloat(h.Get("Retry-After"), 64); err == nil && s > 0 && s <= 60 {
		return time.Duration(s * float64(time.Second))
	}
	return 0
}

// sseReader splits a server-sent-event stream into data payloads. Each read
// must arrive within idle, or the stream fails, like the SDKs' read timeout.
type sseReader struct {
	body   io.ReadCloser
	r      *bufio.Reader
	idle   time.Duration
	cancel context.CancelFunc
	timer  *time.Timer
}

func newSSEReader(body io.ReadCloser, idle time.Duration, cancel context.CancelFunc) *sseReader {
	s := &sseReader{body: body, r: bufio.NewReaderSize(body, 64*1024), idle: idle, cancel: cancel}
	if idle > 0 && cancel != nil {
		s.timer = time.AfterFunc(idle, cancel)
	}
	return s
}

// next returns the event name and joined data lines of the next event.
func (s *sseReader) next() (event, data string, err error) {
	var lines []string
	for {
		line, err := s.r.ReadString('\n')
		if s.timer != nil {
			s.timer.Reset(s.idle)
		}
		if err != nil && (line == "" || err != io.EOF) {
			if len(lines) > 0 && err == io.EOF {
				return event, strings.Join(lines, "\n"), nil
			}
			return "", "", err
		}
		line = strings.TrimRight(line, "\r\n")
		switch {
		case line == "":
			if len(lines) > 0 {
				return event, strings.Join(lines, "\n"), nil
			}
		case strings.HasPrefix(line, ":"):
		case strings.HasPrefix(line, "event:"):
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
		case strings.HasPrefix(line, "data:"):
			lines = append(lines, strings.TrimPrefix(strings.TrimPrefix(line, "data:"), " "))
		}
		if err == io.EOF {
			if len(lines) > 0 {
				return event, strings.Join(lines, "\n"), nil
			}
			return "", "", io.EOF
		}
	}
}

func (s *sseReader) Close() error {
	if s.timer != nil {
		s.timer.Stop()
	}
	if s.cancel != nil {
		s.cancel()
	}
	return s.body.Close()
}
