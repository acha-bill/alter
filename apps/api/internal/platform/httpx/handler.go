// Package httpx is the HTTP layer: handlers that return values, plain-sentence
// errors, and a router with authentication, limits and logging already applied.
package httpx

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
)

// Error is a response the member can act on. Any other error becomes a 500 whose
// cause is logged and never shown.
type Error struct {
	Status  int
	Code    string // stable, snake_case
	Message string // a plain sentence that says what to do
	// Allowance is the plan usage behind a limit_reached error, or nil. Its type must be
	// comparable, because errors.Is compares Errors.
	Allowance any
}

func (e Error) Error() string { return e.Code + ": " + e.Message }

// NotFound is also the answer for another member's resource. Never use 403 for that.
func NotFound(message string) Error {
	return Error{Status: http.StatusNotFound, Code: "not_found", Message: message}
}

// Invalid reports input that must be corrected.
func Invalid(message string) Error {
	return Error{Status: http.StatusUnprocessableEntity, Code: "invalid_input", Message: message}
}

// Conflict reports an action the current state does not allow.
func Conflict(code, message string) Error {
	return Error{Status: http.StatusConflict, Code: code, Message: message}
}

type response struct {
	status int
	body   any
}

// Created answers 201 with v.
func Created(v any) any { return response{http.StatusCreated, v} }

// Accepted answers 202 with v, for work that continues in a job. v may be nil.
func Accepted(v any) any { return response{http.StatusAccepted, v} }

// Func handles a request. A nil value answers 204; anything else is JSON with 200.
type Func func(ctx context.Context, r *http.Request) (any, error)

// Handle adapts fn to net/http.
func Handle(fn Func) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v, err := fn(r.Context(), r)
		if err != nil {
			WriteError(w, r, err)
			return
		}
		status := http.StatusOK
		if res, ok := v.(response); ok {
			status, v = res.status, res.body
		} else if v == nil {
			status = http.StatusNoContent
		}
		write(w, r, status, v)
	})
}

func write(w http.ResponseWriter, r *http.Request, status int, v any) {
	if v == nil {
		w.WriteHeader(status)
		return
	}
	body, err := json.Marshal(v)
	if err != nil {
		stateOf(r.Context()).err = err
		status = http.StatusInternalServerError
		body, _ = json.Marshal(envelope(internalError))
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	w.Write(append(body, '\n'))
}

var internalError = Error{Status: http.StatusInternalServerError, Code: "internal", Message: "Something went wrong on our side. Try again in a moment."}

func envelope(e Error) any {
	body := map[string]any{"code": e.Code, "message": e.Message}
	if e.Allowance != nil {
		body["allowance"] = e.Allowance
	}
	return map[string]any{"error": body}
}

// WriteError renders err. Middleware uses it; handlers return errors instead.
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	var e Error
	var tooLarge *http.MaxBytesError
	var stored *pgconn.PgError
	switch {
	case errors.As(err, &e):
	case errors.As(err, &stored) && (stored.Code == "22021" || stored.Code == "22P05"):
		// JSON may hold a zero character and PostgreSQL text may not.
		e = Invalid("Your text has a character that cannot be saved. Type it again and send it.")
	case errors.As(err, &tooLarge):
		e = Error{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Message: "That is too large to send. Shorten it and try again."}
	default:
		stateOf(r.Context()).err = err
		e = internalError
	}
	stateOf(r.Context()).code = e.Code
	write(w, r, e.Status, envelope(e))
}

// Decode reads a JSON body into T. Unknown fields are refused so that a typo in a
// client never passes silently.
func Decode[T any](r *http.Request) (T, error) {
	var v T
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	err := d.Decode(&v)
	if err == nil {
		if _, extra := d.Token(); extra != io.EOF {
			err = errors.New("trailing data")
		}
	}
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		return v, err
	}
	if err != nil {
		return v, Error{Status: http.StatusBadRequest, Code: "invalid_json", Message: "The request could not be read. Check its fields and try again."}
	}
	return v, nil
}

// PathID reads a UUID path value. A malformed id is a 404, like an unknown one.
func PathID(r *http.Request, name string) (uuid.UUID, error) {
	id, err := uuid.Parse(r.PathValue(name))
	if err != nil {
		return uuid.Nil, NotFound("We could not find that.")
	}
	return id, nil
}

// List is the body of every list response.
type List[T any] struct {
	Items      []T     `json:"items"`
	NextCursor *string `json:"next_cursor"`
}

// Paginate builds a page from up to limit+1 rows. Query with LIMIT limit+1; key
// returns the sort key of an item, which the next request gets back through Page.
func Paginate[T any](rows []T, limit int, key func(T) any) List[T] {
	list := List[T]{Items: rows}
	if len(rows) > limit {
		list.Items = rows[:limit]
		raw, _ := json.Marshal(key(rows[limit-1]))
		next := base64.RawURLEncoding.EncodeToString(raw)
		list.NextCursor = &next
	}
	if list.Items == nil {
		list.Items = []T{}
	}
	return list
}

const (
	defaultLimit = 30
	maxLimit     = 100
)

// Page reads ?limit= and ?cursor=. When a cursor is present it is decoded into
// after, which must have the shape returned by Paginate's key, and more is true.
func Page(r *http.Request, after any) (limit int, more bool, err error) {
	limit = defaultLimit
	if s := r.URL.Query().Get("limit"); s != "" {
		n, err := strconv.Atoi(s)
		if err != nil || n < 1 {
			return 0, false, Invalid("limit must be a number from 1 to 100.")
		}
		limit = min(n, maxLimit)
	}
	s := r.URL.Query().Get("cursor")
	if s == "" {
		return limit, false, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(s)
	if err == nil {
		err = json.Unmarshal(raw, after)
	}
	if err != nil {
		return 0, false, Invalid("That page link is no longer valid. Start again from the first page.")
	}
	return limit, true, nil
}

// describe makes an error safe to log. PostgreSQL messages can quote the values
// a member typed, so only the code and the names of schema objects are kept.
func describe(err error) string {
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return "postgres " + pg.Code + " table=" + pg.TableName + " column=" + pg.ColumnName + " constraint=" + pg.ConstraintName
	}
	return err.Error()
}
