// Package server manages the VPS inventory and server lifecycle (spec 6.2).
package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/your-org/unified-server/apps/api/internal/audit"
	"github.com/your-org/unified-server/apps/api/internal/auth"
	"github.com/your-org/unified-server/apps/api/internal/iam"
	"github.com/your-org/unified-server/apps/api/internal/platform/database"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/apps/api/internal/store"
)

const (
	maxNameLength     = 150
	connectionAgent   = "AGENT"
	errNameTakenField = "is already used by another server"
)

var errNotFound = httpx.NewError(http.StatusNotFound, "SERVER_NOT_FOUND", "Server not found")

// Disconnector closes the live Agent connection of a server, if any.
type Disconnector interface {
	Disconnect(serverID uuid.UUID)
}

// Handler serves the server inventory endpoints.
type Handler struct {
	db      *pgxpool.Pool
	queries *store.Queries
	agents  Disconnector
}

// NewHandler creates a Handler. agents is used to disconnect the Agent of a
// deleted server.
func NewHandler(db *pgxpool.Pool, agents Disconnector) *Handler {
	return &Handler{db: db, queries: store.New(db), agents: agents}
}

// Register mounts the endpoints under /api/v1/servers.
func (h *Handler) Register(api *echo.Group, requireSession echo.MiddlewareFunc) {
	g := api.Group("/servers", requireSession)
	g.GET("", h.list)
	g.POST("", h.create)
	g.GET("/:id", h.get)
	g.PATCH("/:id", h.update)
	g.DELETE("/:id", h.remove)
}

// DTO is the server representation shared with the dashboard
// (apps/web/src/features/servers/api.ts).
type DTO struct {
	ID            uuid.UUID `json:"id"`
	Name          string    `json:"name"`
	Status        string    `json:"status"`
	CanBuild      bool      `json:"can_build"`
	Hostname      *string   `json:"hostname"`
	IPAddress     *string   `json:"ip_address"`
	OSName        *string   `json:"os_name"`
	Architecture  *string   `json:"architecture"`
	DockerVersion *string   `json:"docker_version"`
	Agent         *AgentDTO `json:"agent"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// AgentDTO is the Agent of a server. It is null until an Agent registers.
type AgentDTO struct {
	ID                   uuid.UUID  `json:"id"`
	Version              *string    `json:"version"`
	LastSeenAt           *time.Time `json:"last_seen_at"`
	CertificateExpiresAt *time.Time `json:"certificate_expires_at"`
	RevokedAt            *time.Time `json:"revoked_at"`
}

type createRequest struct {
	Name     string `json:"name"`
	CanBuild bool   `json:"can_build"`
}

type updateRequest struct {
	Name     *string `json:"name"`
	CanBuild *bool   `json:"can_build"`
}

func (h *Handler) list(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	if err := iam.Check(p.Role(), iam.ActionServerView); err != nil {
		return err
	}
	limit, offset, err := httpx.ParsePage(c)
	if err != nil {
		return err
	}
	rows, err := h.queries.ListServers(c.Request().Context(), store.ListServersParams{
		OrganizationID: p.OrganizationID(),
		RowLimit:       int32(limit + 1),
		RowOffset:      int32(offset),
	})
	if err != nil {
		return err
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	items := make([]DTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toDTO(store.GetServerRow(row)))
	}
	return httpx.DataWithMeta(c, http.StatusOK, items, httpx.PageMeta{Limit: limit, Offset: offset, HasMore: hasMore})
}

func (h *Handler) create(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	if err := iam.Check(p.Role(), iam.ActionServerCreate); err != nil {
		return err
	}
	var req createRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	name, problem := validateName(req.Name)
	if problem != "" {
		return httpx.Invalid(map[string]string{"name": problem})
	}

	ctx := c.Request().Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	q := h.queries.WithTx(tx)
	id, err := q.CreateServer(ctx, store.CreateServerParams{
		OrganizationID: p.OrganizationID(),
		Name:           name,
		ConnectionMode: connectionAgent,
		CanBuild:       req.CanBuild,
	})
	if database.IsError(err, database.UniqueViolation) {
		return httpx.Invalid(map[string]string{"name": errNameTakenField})
	}
	if err != nil {
		return err
	}
	if err := audit.Record(ctx, q, audit.Event{
		OrganizationID: p.OrganizationID(),
		ActorID:        &p.User.ID,
		Action:         audit.ActionServerCreate,
		ResourceType:   audit.ResourceTypeServer,
		ResourceID:     &id,
		Metadata:       map[string]any{"name": name, "can_build": req.CanBuild},
		IPAddress:      c.RealIP(),
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	created, err := h.queries.GetServer(ctx, store.GetServerParams{ID: id, OrganizationID: p.OrganizationID()})
	if err != nil {
		return err
	}
	return httpx.Data(c, http.StatusCreated, toDTO(created))
}

func (h *Handler) get(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	if err := iam.Check(p.Role(), iam.ActionServerView); err != nil {
		return errNotFound
	}
	current, err := h.load(c, p)
	if err != nil {
		return err
	}
	return httpx.Data(c, http.StatusOK, toDTO(current))
}

func (h *Handler) update(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	current, err := h.load(c, p)
	if err != nil {
		return err
	}
	if err := iam.Check(p.Role(), iam.ActionServerUpdate); err != nil {
		return err
	}
	var req updateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}

	name, canBuild := current.Name, current.CanBuild
	if req.Name != nil {
		clean, problem := validateName(*req.Name)
		if problem != "" {
			return httpx.Invalid(map[string]string{"name": problem})
		}
		name = clean
	}
	if req.CanBuild != nil {
		canBuild = *req.CanBuild
	}

	ctx := c.Request().Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	q := h.queries.WithTx(tx)
	n, err := q.UpdateServer(ctx, store.UpdateServerParams{
		Name:           name,
		CanBuild:       canBuild,
		ID:             current.ID,
		OrganizationID: p.OrganizationID(),
	})
	if database.IsError(err, database.UniqueViolation) {
		return httpx.Invalid(map[string]string{"name": errNameTakenField})
	}
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound // Deleted in the meantime.
	}
	if err := audit.Record(ctx, q, audit.Event{
		OrganizationID: p.OrganizationID(),
		ActorID:        &p.User.ID,
		Action:         audit.ActionServerUpdate,
		ResourceType:   audit.ResourceTypeServer,
		ResourceID:     &current.ID,
		Metadata:       map[string]any{"name": name, "can_build": canBuild},
		IPAddress:      c.RealIP(),
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	updated, err := h.queries.GetServer(ctx, store.GetServerParams{ID: current.ID, OrganizationID: p.OrganizationID()})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound
	}
	if err != nil {
		return err
	}
	return httpx.Data(c, http.StatusOK, toDTO(updated))
}

// remove deletes the server with its Agent record and registration tokens,
// and closes the Agent's connection. Servers still referenced by deployment
// targets, builds, or runtime services cannot be deleted.
func (h *Handler) remove(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	current, err := h.load(c, p)
	if err != nil {
		return err
	}
	if err := iam.Check(p.Role(), iam.ActionServerDelete); err != nil {
		return err
	}

	ctx := c.Request().Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	q := h.queries.WithTx(tx)
	if err := q.DeleteRegistrationTokensForServer(ctx, current.ID); err != nil {
		return err
	}
	if err := q.DeleteAgentForServer(ctx, current.ID); err != nil {
		return err
	}
	n, err := q.DeleteServer(ctx, store.DeleteServerParams{ID: current.ID, OrganizationID: p.OrganizationID()})
	if database.IsError(err, database.ForeignKeyViolation) {
		return httpx.NewError(http.StatusConflict, "SERVER_IN_USE",
			"The server is still used by deployment targets, builds, or services")
	}
	if err != nil {
		return err
	}
	if n == 0 {
		return errNotFound
	}
	if err := audit.Record(ctx, q, audit.Event{
		OrganizationID: p.OrganizationID(),
		ActorID:        &p.User.ID,
		Action:         audit.ActionServerDelete,
		ResourceType:   audit.ResourceTypeServer,
		ResourceID:     &current.ID,
		Metadata:       map[string]any{"name": current.Name},
		IPAddress:      c.RealIP(),
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// The certificate no longer maps to a server, so a reconnect is rejected.
	h.agents.Disconnect(current.ID)
	return c.NoContent(http.StatusNoContent)
}

// load returns the server named in the path if it belongs to the user's
// organization. Malformed IDs, unknown IDs, and other organizations' servers
// all get the same 404.
func (h *Handler) load(c echo.Context, p *auth.Principal) (store.GetServerRow, error) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return store.GetServerRow{}, errNotFound
	}
	row, err := h.queries.GetServer(c.Request().Context(), store.GetServerParams{ID: id, OrganizationID: p.OrganizationID()})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.GetServerRow{}, errNotFound
	}
	return row, err
}

func validateName(name string) (clean, problem string) {
	clean = strings.TrimSpace(name)
	switch {
	case clean == "":
		return "", "is required"
	case utf8.RuneCountInString(clean) > maxNameLength:
		return "", fmt.Sprintf("must be at most %d characters", maxNameLength)
	}
	return clean, ""
}

func toDTO(r store.GetServerRow) DTO {
	d := DTO{
		ID:            r.ID,
		Name:          r.Name,
		Status:        r.Status,
		CanBuild:      r.CanBuild,
		Hostname:      r.Hostname,
		IPAddress:     r.IpAddress,
		OSName:        r.OsName,
		Architecture:  r.Architecture,
		DockerVersion: r.DockerVersion,
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
	}
	if r.AgentID != nil {
		d.Agent = &AgentDTO{
			ID:                   *r.AgentID,
			Version:              r.AgentVersion,
			LastSeenAt:           r.AgentLastSeenAt,
			CertificateExpiresAt: r.AgentCertificateExpiresAt,
			RevokedAt:            r.AgentRevokedAt,
		}
	}
	return d
}
