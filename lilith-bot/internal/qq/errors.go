package qq

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// APIError is one failed QQ OpenAPI call. It keeps enough context for callers
// to decide between a retry, an active-message fallback, or giving up.
type APIError struct {
	HTTPStatus int
	Code       int
	Message    string
	TraceID    string
	Body       string
	RetryAfter time.Duration
	Err        error

	unsupported bool
}

// Error deliberately excludes request headers (and therefore the token).
func (e *APIError) Error() string {
	if e == nil {
		return "<nil>"
	}
	var b strings.Builder
	b.WriteString("qq: ")
	if e.HTTPStatus != 0 {
		fmt.Fprintf(&b, "http %d", e.HTTPStatus)
		if e.Code != 0 {
			fmt.Fprintf(&b, " code %d", e.Code)
		}
		if e.Message != "" {
			b.WriteString(": ")
			b.WriteString(e.Message)
		}
	} else if e.Code != 0 {
		fmt.Fprintf(&b, "code %d", e.Code)
		if e.Message != "" {
			b.WriteString(": ")
			b.WriteString(e.Message)
		}
	} else if e.Message != "" {
		b.WriteString(e.Message)
	} else if e.Err != nil {
		b.WriteString(e.Err.Error())
	} else {
		b.WriteString("request failed")
	}
	if e.TraceID != "" {
		b.WriteString(" (trace ")
		b.WriteString(e.TraceID)
		b.WriteString(")")
	}
	if e.HTTPStatus == 0 && e.Err != nil && e.Message != "" {
		b.WriteString(": ")
		b.WriteString(e.Err.Error())
	}
	return b.String()
}

// Unwrap lets errors.Is/As see transport errors.
func (e *APIError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Retryable reports errors that are safe to retry at the outbound layer
// (rate limits, 5xx and transport/timeout failures). Token failures are
// handled once inside the request layer and are not retryable again here.
func (e *APIError) Retryable() bool {
	if e == nil {
		return false
	}
	if e.IsTokenInvalid() || e.IsDuplicate() || e.IsPassiveExhausted() || e.IsActiveBlocked() || e.IsUnsupported() {
		return false
	}
	if e.HTTPStatus == http.StatusTooManyRequests {
		return true
	}
	if e.HTTPStatus >= 500 && e.HTTPStatus <= 599 {
		return true
	}
	switch e.Code {
	case 40034004, 40034100, 50055001, 50055002:
		return true
	}
	if e.HTTPStatus == 0 && e.Err != nil {
		return !errors.Is(e.Err, context.Canceled)
	}
	return false
}

// IsTokenInvalid reports that the access token was rejected or missing.
func (e *APIError) IsTokenInvalid() bool {
	if e == nil {
		return false
	}
	if e.HTTPStatus == http.StatusUnauthorized {
		return true
	}
	switch e.Code {
	case 11241, 11243, 11252:
		return true
	}
	return false
}

// IsDuplicate is the platform's "same msg_id+msg_seq sent twice" answer.
// Callers may treat it as proof that an earlier ambiguous attempt succeeded.
func (e *APIError) IsDuplicate() bool {
	return e != nil && e.Code == 40054005
}

// IsPassiveExhausted reports that the quoted message can no longer be used
// for a passive reply (window expired, invalid id, quota used up).
func (e *APIError) IsPassiveExhausted() bool {
	if e == nil {
		return false
	}
	switch e.Code {
	case 40034128, 40034005, 40034024, 40034025, 40034026, 304103:
		return true
	}
	return false
}

// IsActiveBlocked reports that the user or the group refuses active messages.
func (e *APIError) IsActiveBlocked() bool {
	if e == nil {
		return false
	}
	switch e.Code {
	case 40034105, 40054013, 40054004:
		return true
	}
	return false
}

// IsUnsupported reports a message feature or type this transport cannot send.
func (e *APIError) IsUnsupported() bool {
	if e == nil {
		return false
	}
	if e.unsupported {
		return true
	}
	switch e.Code {
	case 340069, 304004, 304036, 304061, 40034106, 40034127, 850019, 10000:
		return true
	}
	return false
}

func localError(msg string) *APIError {
	return &APIError{Message: msg}
}

func localUnsupported(msg string) *APIError {
	return &APIError{Message: msg, unsupported: true}
}

// flexInt accepts both JSON numbers and quoted numbers (QQ emits expires_in
// as a string in some versions).
type flexInt int

type flexInt64 int64

func (f *flexInt) UnmarshalJSON(b []byte) error {
	v, err := parseFlexInt64(b)
	if err != nil {
		return err
	}
	*f = flexInt(v)
	return nil
}

func (f *flexInt64) UnmarshalJSON(b []byte) error {
	v, err := parseFlexInt64(b)
	if err != nil {
		return err
	}
	*f = flexInt64(v)
	return nil
}

func parseFlexInt64(b []byte) (int64, error) {
	s := strings.TrimSpace(string(b))
	if s == "" || s == "null" {
		return 0, nil
	}
	if strings.HasPrefix(s, `"`) {
		var v string
		if err := json.Unmarshal(b, &v); err != nil {
			return 0, err
		}
		s = strings.TrimSpace(v)
		if s == "" {
			return 0, nil
		}
	}
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		return v, nil
	}
	if v, err := strconv.ParseFloat(s, 64); err == nil {
		return int64(v), nil
	}
	return 0, fmt.Errorf("invalid integer %q", s)
}

func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.ParseFloat(v, 64); err == nil && secs > 0 {
		return time.Duration(secs * float64(time.Second))
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

func headerTrace(h http.Header) string {
	for _, name := range []string{"X-Tps-trace-ID", "X-Trace-Id", "X-Request-Id"} {
		if v := strings.TrimSpace(h.Get(name)); v != "" {
			return v
		}
	}
	return ""
}

// errorEnvelope is the union of the shapes QQ uses for failures. Newer v2
// endpoints return err_code; the token endpoint uses code.
type errorEnvelope struct {
	ErrCode *flexInt `json:"err_code"`
	Code    *flexInt `json:"code"`
	Message string   `json:"message"`
	Msg     string   `json:"msg"`
	TraceID string   `json:"trace_id"`
}

func parseAPIError(status int, h http.Header, body []byte) *APIError {
	e := &APIError{
		HTTPStatus: status,
		Body:       string(body),
		TraceID:    headerTrace(h),
		RetryAfter: parseRetryAfter(h.Get("Retry-After")),
	}
	var env errorEnvelope
	if len(body) > 0 && json.Unmarshal(body, &env) == nil {
		if env.ErrCode != nil {
			e.Code = int(*env.ErrCode)
		} else if env.Code != nil {
			e.Code = int(*env.Code)
		}
		e.Message = env.Message
		if e.Message == "" {
			e.Message = env.Msg
		}
		if env.TraceID != "" {
			e.TraceID = env.TraceID
		}
	}
	if e.Message == "" {
		txt := strings.TrimSpace(string(body))
		if len(txt) > 400 {
			txt = txt[:400] + "…"
		}
		if txt != "" {
			e.Message = "unexpected response: " + txt
		} else {
			e.Message = fmt.Sprintf("unexpected HTTP status %d", status)
		}
	}
	return e
}

// inspectSuccess turns a 2xx body into its raw JSON or an APIError when the
// body carries a non-zero err_code/code. QQ sometimes reports business errors
// with HTTP 200.
func inspectSuccess(status int, h http.Header, body []byte) (json.RawMessage, *APIError) {
	if len(body) == 0 {
		return nil, nil
	}
	var env errorEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, &APIError{
			HTTPStatus: status,
			Message:    "invalid JSON response",
			Body:       string(body),
			TraceID:    headerTrace(h),
			Err:        err,
		}
	}
	code := 0
	if env.ErrCode != nil {
		code = int(*env.ErrCode)
	} else if env.Code != nil {
		code = int(*env.Code)
	}
	if code != 0 {
		return nil, parseAPIError(status, h, body)
	}
	out := make(json.RawMessage, len(body))
	copy(out, body)
	return out, nil
}
