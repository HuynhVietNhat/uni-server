// Package runtime exposes the Docker state of servers: engine information,
// containers, their logs, and networks (spec 6.2 "Docker runtime info",
// 6.9, 11.3). Every read goes through the operation authorization layer to
// the server's Agent; nothing is cached in the database.
package runtime

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"

	"github.com/your-org/unified-server/apps/api/internal/auth"
	"github.com/your-org/unified-server/apps/api/internal/iam"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/apps/api/internal/store"
	"github.com/your-org/unified-server/packages/protocol"

	"github.com/your-org/unified-server/apps/api/internal/agent"
)

const defaultLogTail = 200

var errServerNotFound = httpx.NewError(http.StatusNotFound, "SERVER_NOT_FOUND", "Server not found")

// Handler serves the runtime endpoints.
type Handler struct {
	queries  *store.Queries
	operator *agent.Operator
}

// NewHandler creates a Handler.
func NewHandler(queries *store.Queries, operator *agent.Operator) *Handler {
	return &Handler{queries: queries, operator: operator}
}

// Register mounts the endpoints under /api/v1/servers/:id.
func (h *Handler) Register(api *echo.Group, requireSession echo.MiddlewareFunc) {
	g := api.Group("/servers/:id", requireSession)
	g.GET("/runtime", h.runtimeInfo)
	g.GET("/containers", h.containers)
	g.GET("/containers/:container/logs", h.logs)
	g.GET("/networks", h.networks)
}

func (h *Handler) runtimeInfo(c echo.Context) error {
	return h.run(c, protocol.OpDockerInfo, struct{}{}, new(protocol.DockerInfo))
}

func (h *Handler) containers(c echo.Context) error {
	all := c.QueryParam("all") != "false" // Stopped containers are shown by default.
	return h.run(c, protocol.OpDockerListContainers, protocol.ListContainersRequest{All: all}, new(protocol.ListContainersResult))
}

func (h *Handler) networks(c echo.Context) error {
	return h.run(c, protocol.OpDockerListNetworks, struct{}{}, new(protocol.ListNetworksResult))
}

func (h *Handler) logs(c echo.Context) error {
	req := protocol.ContainerLogsRequest{Container: c.Param("container"), Tail: defaultLogTail}
	if v := c.QueryParam("tail"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil {
			return httpx.Invalid(map[string]string{"tail": "must be a number"})
		}
		req.Tail = n
	}
	if v := c.QueryParam("since"); v != "" {
		t, err := time.Parse(time.RFC3339Nano, v)
		if err != nil {
			return httpx.Invalid(map[string]string{"since": "must be an RFC 3339 time"})
		}
		req.Since = &t
	}
	return h.run(c, protocol.OpContainerLogs, req, new(protocol.ContainerLogsResult))
}

// run checks that the server is visible to the user, dispatches the
// operation, and returns its result decoded into out. Decoding into the
// expected type means only known fields ever reach the dashboard.
func (h *Handler) run(c echo.Context, opType protocol.OperationType, payload, out any) error {
	p := auth.PrincipalFrom(c)
	if !iam.Can(p.Role(), iam.ActionServerView) {
		return errServerNotFound
	}
	serverID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return errServerNotFound
	}
	ctx := c.Request().Context()
	if _, err := h.queries.GetServer(ctx, store.GetServerParams{ID: serverID, OrganizationID: p.OrganizationID()}); errors.Is(err, pgx.ErrNoRows) {
		return errServerNotFound
	} else if err != nil {
		return err
	}

	raw, err := h.operator.Run(ctx, p.Role(), serverID, opType, payload)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return httpx.NewError(http.StatusBadGateway, "AGENT_INVALID_RESULT", "The agent returned an invalid result")
	}
	return httpx.Data(c, http.StatusOK, out)
}
