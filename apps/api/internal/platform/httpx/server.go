// Package httpx configures the Echo HTTP server: middleware, CSRF protection,
// the JSON envelopes (spec 6), and health endpoints.
package httpx

import (
	"context"
	"errors"
	"log/slog"
	"net/http"

	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
)

// CSRF double-submit settings. The dashboard reads the token from
// GET /api/v1/auth/csrf (or the cookie) and sends it back in the header on
// every POST, PUT, PATCH, and DELETE request.
const (
	CSRFHeader     = "X-CSRF-Token"
	CSRFCookie     = "unified_csrf"
	CSRFContextKey = "csrf"
)

// Pinger reports whether a dependency is reachable.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Options configures the HTTP server.
type Options struct {
	// SecureCookies marks cookies Secure. Disable it only for local HTTP
	// development.
	SecureCookies bool
}

// New returns an Echo instance with the standard middleware, the error
// envelope, and the health endpoints. API routes are registered on the
// returned /api/v1 group, which is protected against CSRF.
//
//   - GET /healthz: the process is running (liveness).
//   - GET /readyz: the database is reachable (readiness).
func New(logger *slog.Logger, db Pinger, opts Options) (*echo.Echo, *echo.Group) {
	e := echo.New()
	e.HideBanner = true
	e.HidePort = true
	e.HTTPErrorHandler = errorHandler(logger)

	// Trust X-Forwarded-For only when the request comes from a private
	// address (the reverse proxy). Otherwise clients could spoof their IP
	// and bypass per-IP login limits.
	e.IPExtractor = echo.ExtractIPFromXFFHeader()

	// Order matters: the request logger wraps Recover so that recovered
	// panics are logged as 500 responses.
	e.Use(middleware.RequestID())
	e.Use(requestLogger(logger))
	e.Use(middleware.Recover())
	e.Use(middleware.BodyLimit("1M"))

	e.GET("/healthz", func(c echo.Context) error {
		return c.String(http.StatusOK, "ok")
	})
	e.GET("/readyz", func(c echo.Context) error {
		if err := db.Ping(c.Request().Context()); err != nil {
			return NewError(http.StatusServiceUnavailable, "DATABASE_UNAVAILABLE", "Database is not reachable")
		}
		return c.String(http.StatusOK, "ready")
	})

	api := e.Group("/api/v1")
	api.Use(csrf(opts.SecureCookies))
	return e, api
}

func csrf(secure bool) echo.MiddlewareFunc {
	rejectCSRF := func(error, echo.Context) error {
		return NewError(http.StatusForbidden, "CSRF_TOKEN_INVALID", "Missing or invalid CSRF token")
	}
	return middleware.CSRFWithConfig(middleware.CSRFConfig{
		TokenLookup:    "header:" + CSRFHeader,
		ContextKey:     CSRFContextKey,
		CookieName:     CSRFCookie,
		CookiePath:     "/",
		CookieSecure:   secure,
		CookieSameSite: http.SameSiteStrictMode,
		ErrorHandler:   rejectCSRF,
	})
}

func requestLogger(logger *slog.Logger) echo.MiddlewareFunc {
	skipHealth := func(c echo.Context) bool {
		return c.Path() == "/healthz"
	}
	logValues := func(c echo.Context, v middleware.RequestLoggerValues) error {
		attrs := []slog.Attr{
			slog.String("method", v.Method),
			slog.String("uri", v.URI),
			slog.Int("status", v.Status),
			slog.Duration("latency", v.Latency),
			slog.String("request_id", v.RequestID),
		}
		level := slog.LevelInfo
		if v.Error != nil {
			attrs = append(attrs, slog.String("error", v.Error.Error()))
			if v.Status >= http.StatusInternalServerError {
				level = slog.LevelError
			}
		}
		logger.LogAttrs(c.Request().Context(), level, "request", attrs...)
		return nil
	}

	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		Skipper:       skipHealth,
		LogStatus:     true,
		LogURI:        true,
		LogMethod:     true,
		LogLatency:    true,
		LogRequestID:  true,
		LogError:      true,
		HandleError:   true,
		LogValuesFunc: logValues,
	})
}

// errorHandler writes every error as the JSON error envelope. Internal
// errors never expose their details to the client; they are logged by the
// request logger instead.
func errorHandler(logger *slog.Logger) echo.HTTPErrorHandler {
	return func(err error, c echo.Context) {
		if c.Response().Committed {
			return
		}

		apiErr := toAPIError(err)
		var writeErr error
		if c.Request().Method == http.MethodHead {
			writeErr = c.NoContent(apiErr.Status)
		} else {
			writeErr = c.JSON(apiErr.Status, ErrorBody{Error: ErrorDetail{
				Code:    apiErr.Code,
				Message: apiErr.Message,
				Details: apiErr.Details,
			}})
		}
		if writeErr != nil {
			logger.Error("write error response", "error", writeErr)
		}
	}
}

func toAPIError(err error) *Error {
	var apiErr *Error
	if errors.As(err, &apiErr) {
		return apiErr
	}
	var httpErr *echo.HTTPError
	if errors.As(err, &httpErr) {
		return NewError(httpErr.Code, codeForStatus(httpErr.Code), http.StatusText(httpErr.Code))
	}
	return NewError(http.StatusInternalServerError, "INTERNAL", "Internal server error")
}

func codeForStatus(status int) string {
	switch status {
	case http.StatusBadRequest:
		return "BAD_REQUEST"
	case http.StatusUnauthorized:
		return "UNAUTHENTICATED"
	case http.StatusForbidden:
		return "FORBIDDEN"
	case http.StatusNotFound:
		return "NOT_FOUND"
	case http.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case http.StatusConflict:
		return "CONFLICT"
	case http.StatusRequestEntityTooLarge:
		return "PAYLOAD_TOO_LARGE"
	case http.StatusTooManyRequests:
		return "RATE_LIMITED"
	case http.StatusServiceUnavailable:
		return "UNAVAILABLE"
	}
	if status >= http.StatusInternalServerError {
		return "INTERNAL"
	}
	return "ERROR"
}
