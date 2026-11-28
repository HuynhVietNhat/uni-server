package httpx

import "net/http"

// ErrorBody is the error envelope returned by every endpoint (spec 6):
//
//	{"error": {"code": "DEPLOYMENT_FAILED", "message": "...", "details": {}}}
type ErrorBody struct {
	Error ErrorDetail `json:"error"`
}

// ErrorDetail is the content of the error envelope.
type ErrorDetail struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// Error is an API error with an HTTP status and a stable, machine-readable
// code. Handlers return it; the error handler turns it into ErrorBody.
type Error struct {
	Status  int
	Code    string
	Message string
	Details map[string]any
}

// NewError creates an API error.
func NewError(status int, code, message string) *Error {
	return &Error{Status: status, Code: code, Message: message}
}

// Invalid returns a 422 VALIDATION_FAILED error with one message per invalid
// field, for example {"fields": {"email": "must be a valid email address"}}.
func Invalid(fields map[string]string) *Error {
	return &Error{
		Status:  http.StatusUnprocessableEntity,
		Code:    "VALIDATION_FAILED",
		Message: "Some fields are invalid",
		Details: map[string]any{"fields": fields},
	}
}

func (e *Error) Error() string {
	return e.Code + ": " + e.Message
}
