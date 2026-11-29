package agent

import (
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/your-org/unified-server/apps/api/internal/audit"
	"github.com/your-org/unified-server/apps/api/internal/auth"
	"github.com/your-org/unified-server/apps/api/internal/iam"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/apps/api/internal/store"
)

// RegistrationTokenTTL is how long an install command stays valid (spec 15.3).
const RegistrationTokenTTL = time.Hour

const serverStatusOffline = "OFFLINE"

var (
	errServerNotFound = httpx.NewError(http.StatusNotFound, "SERVER_NOT_FOUND", "Server not found")
	errAgentNotFound  = httpx.NewError(http.StatusNotFound, "AGENT_NOT_FOUND", "Agent not found")
)

// Handler serves the dashboard endpoints for Agents: issuing install
// commands (spec 6.2) and revoking Agents (spec 6.3).
type Handler struct {
	db        *pgxpool.Pool
	queries   *store.Queries
	hub       *Hub
	publicURL string
}

// NewHandler creates a Handler. publicURL is the dashboard's external URL,
// which serves the install script.
func NewHandler(db *pgxpool.Pool, hub *Hub, publicURL string) *Handler {
	return &Handler{db: db, queries: store.New(db), hub: hub, publicURL: publicURL}
}

// Register mounts the endpoints on the /api/v1 group.
func (h *Handler) Register(api *echo.Group, requireSession echo.MiddlewareFunc) {
	api.POST("/servers/:id/install-agent", h.createInstallCommand, requireSession)
	api.POST("/agents/:id/revoke", h.revoke, requireSession)
}

type installCommandDTO struct {
	Command   string    `json:"command"`
	ExpiresAt time.Time `json:"expires_at"`
}

// createInstallCommand issues a one-time registration token for the server
// and returns the install command that embeds it. The token is shown only
// in this response; earlier unused tokens of the server are revoked.
func (h *Handler) createInstallCommand(c echo.Context) error {
	p := auth.PrincipalFrom(c)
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
	if err := iam.Check(p.Role(), iam.ActionAgentInstall); err != nil {
		return err
	}

	token, tokenHash, err := newRegistrationToken()
	if err != nil {
		return err
	}
	expiresAt := time.Now().Add(RegistrationTokenTTL).UTC()

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	q := h.queries.WithTx(tx)
	if err := q.RevokeUnusedRegistrationTokens(ctx, serverID); err != nil {
		return err
	}
	if err := q.CreateRegistrationToken(ctx, store.CreateRegistrationTokenParams{
		ServerID:  serverID,
		TokenHash: tokenHash,
		CreatedBy: &p.User.ID,
		ExpiresAt: expiresAt,
	}); err != nil {
		return err
	}
	if err := audit.Record(ctx, q, audit.Event{
		OrganizationID: p.OrganizationID(),
		ActorID:        &p.User.ID,
		Action:         audit.ActionAgentInstall,
		ResourceType:   audit.ResourceTypeServer,
		ResourceID:     &serverID,
		Metadata:       map[string]any{"expires_at": expiresAt},
		IPAddress:      c.RealIP(),
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	// The token's alphabet ([A-Za-z0-9_-]) is safe in a shell command.
	command := fmt.Sprintf("curl -fsSL %s/agent/v1/install.sh | sudo UNIFIED_TOKEN=%s sh", h.publicURL, token)
	return httpx.Data(c, http.StatusCreated, installCommandDTO{Command: command, ExpiresAt: expiresAt})
}

// revoke revokes the Agent: its certificate is rejected from then on, its
// live connection is closed, and unused registration tokens of its server
// are revoked. Revoking an already revoked Agent succeeds.
func (h *Handler) revoke(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	agentID, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return errAgentNotFound
	}
	ctx := c.Request().Context()
	agent, err := h.queries.GetAgent(ctx, store.GetAgentParams{ID: agentID, OrganizationID: p.OrganizationID()})
	if errors.Is(err, pgx.ErrNoRows) {
		return errAgentNotFound
	}
	if err != nil {
		return err
	}
	if err := iam.Check(p.Role(), iam.ActionAgentRevoke); err != nil {
		return err
	}
	if agent.RevokedAt != nil {
		h.hub.Disconnect(agent.ServerID)
		return c.NoContent(http.StatusNoContent)
	}

	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	q := h.queries.WithTx(tx)
	if err := q.RevokeAgent(ctx, agent.ID); err != nil {
		return err
	}
	if err := q.RevokeUnusedRegistrationTokens(ctx, agent.ServerID); err != nil {
		return err
	}
	if err := q.SetServerStatus(ctx, store.SetServerStatusParams{ID: agent.ServerID, Status: serverStatusOffline}); err != nil {
		return err
	}
	if err := audit.Record(ctx, q, audit.Event{
		OrganizationID: p.OrganizationID(),
		ActorID:        &p.User.ID,
		Action:         audit.ActionAgentRevoke,
		ResourceType:   audit.ResourceTypeAgent,
		ResourceID:     &agent.ID,
		Metadata:       map[string]any{"server_id": agent.ServerID},
		IPAddress:      c.RealIP(),
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	h.hub.Disconnect(agent.ServerID)
	return c.NoContent(http.StatusNoContent)
}
