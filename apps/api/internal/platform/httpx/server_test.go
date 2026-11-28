package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakePinger struct{ err error }

func (f fakePinger) Ping(context.Context) error { return f.err }

func serve(t *testing.T, db Pinger, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	e, _ := New(slog.New(slog.NewTextHandler(io.Discard, nil)), db, Options{})
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func decodeError(t *testing.T, rec *httptest.ResponseRecorder) ErrorBody {
	t.Helper()
	var body ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("response is not the error envelope: %v (body %q)", err, rec.Body.String())
	}
	return body
}

func TestHealthz(t *testing.T) {
	rec := serve(t, fakePinger{}, http.MethodGet, "/healthz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestReadyzWhenDatabaseIsUp(t *testing.T) {
	rec := serve(t, fakePinger{}, http.MethodGet, "/readyz")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

func TestReadyzWhenDatabaseIsDown(t *testing.T) {
	rec := serve(t, fakePinger{err: errors.New("connection refused")}, http.MethodGet, "/readyz")
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
	if got := decodeError(t, rec).Error.Code; got != "DATABASE_UNAVAILABLE" {
		t.Errorf("code = %q, want DATABASE_UNAVAILABLE", got)
	}
}

func TestUnknownRouteUsesErrorEnvelope(t *testing.T) {
	rec := serve(t, fakePinger{}, http.MethodGet, "/api/v1/does-not-exist")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
	}
	if got := decodeError(t, rec).Error.Code; got != "NOT_FOUND" {
		t.Errorf("code = %q, want NOT_FOUND", got)
	}
}

func TestPostWithoutCSRFTokenIsRejected(t *testing.T) {
	rec := serve(t, fakePinger{}, http.MethodPost, "/api/v1/auth/login")
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
	if got := decodeError(t, rec).Error.Code; got != "CSRF_TOKEN_INVALID" {
		t.Errorf("code = %q, want CSRF_TOKEN_INVALID", got)
	}
}

func TestSafeRequestReceivesCSRFCookie(t *testing.T) {
	rec := serve(t, fakePinger{}, http.MethodGet, "/api/v1/does-not-exist")
	for _, c := range rec.Result().Cookies() {
		if c.Name == CSRFCookie && c.Value != "" {
			return
		}
	}
	t.Fatalf("no %s cookie in response", CSRFCookie)
}
