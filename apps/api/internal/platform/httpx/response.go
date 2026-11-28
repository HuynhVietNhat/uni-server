package httpx

import (
	"encoding/json"
	"net/http"

	"github.com/labstack/echo/v4"
)

// DataBody is the success envelope (spec 6): {"data": ..., "meta": ...}.
type DataBody struct {
	Data any `json:"data"`
	Meta any `json:"meta,omitempty"`
}

// Data writes v inside the success envelope.
func Data(c echo.Context, status int, v any) error {
	return c.JSON(status, DataBody{Data: v})
}

// DataWithMeta writes v and meta (for example pagination) in the success
// envelope.
func DataWithMeta(c echo.Context, status int, v, meta any) error {
	return c.JSON(status, DataBody{Data: v, Meta: meta})
}

// BindJSON decodes the JSON request body into v. Unknown fields are rejected
// so that typos in field names surface as errors instead of being ignored.
func BindJSON(c echo.Context, v any) error {
	dec := json.NewDecoder(c.Request().Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return NewError(http.StatusBadRequest, "INVALID_JSON", "Request body must be a valid JSON object with known fields")
	}
	return nil
}
