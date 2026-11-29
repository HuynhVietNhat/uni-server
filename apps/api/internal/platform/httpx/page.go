package httpx

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

const (
	defaultPageSize = 50
	maxPageSize     = 200
	maxOffset       = 1_000_000
)

// PageMeta is the pagination metadata of collection endpoints (spec 6).
type PageMeta struct {
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	HasMore bool `json:"has_more"`
}

// ParsePage reads the ?limit and ?offset query parameters. Missing values use
// the defaults; invalid values return a 400 INVALID_PAGINATION error.
func ParsePage(c echo.Context) (limit, offset int, err error) {
	limit, offset, problem := parsePage(c.QueryParam("limit"), c.QueryParam("offset"))
	if problem != "" {
		return 0, 0, NewError(http.StatusBadRequest, "INVALID_PAGINATION", problem)
	}
	return limit, offset, nil
}

func parsePage(limitParam, offsetParam string) (limit, offset int, problem string) {
	limit, offset = defaultPageSize, 0
	if limitParam != "" {
		n, err := strconv.Atoi(limitParam)
		if err != nil || n < 1 || n > maxPageSize {
			return 0, 0, fmt.Sprintf("limit must be between 1 and %d", maxPageSize)
		}
		limit = n
	}
	if offsetParam != "" {
		n, err := strconv.Atoi(offsetParam)
		if err != nil || n < 0 || n > maxOffset {
			return 0, 0, fmt.Sprintf("offset must be between 0 and %d", maxOffset)
		}
		offset = n
	}
	return limit, offset, ""
}
