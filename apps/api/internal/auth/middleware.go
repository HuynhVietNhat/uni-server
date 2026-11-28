package auth

import (
	"errors"
	"net/http"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v4"

	"github.com/your-org/unified-server/apps/api/internal/iam"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/apps/api/internal/store"
)

const principalKey = "auth.principal"

var (
	errUnauthenticated = httpx.NewError(http.StatusUnauthorized, "UNAUTHENTICATED", "Sign in to continue")
	errNoOrganization  = httpx.NewError(http.StatusForbidden, "NO_ORGANIZATION", "Your account does not belong to an organization")
)

// Principal is the authenticated user of a request and the organization they
// act in.
type Principal struct {
	User       store.User
	SessionID  uuid.UUID
	Membership store.GetPrimaryMembershipRow
}

// OrganizationID returns the organization the user acts in.
func (p *Principal) OrganizationID() uuid.UUID {
	return p.Membership.OrganizationID
}

// Role returns the user's role in that organization.
func (p *Principal) Role() iam.Role {
	return iam.Role(p.Membership.Role)
}

// RequireSession rejects requests without a valid, unexpired, unrevoked
// session and stores the Principal for the handler (see PrincipalFrom).
func (h *Handler) RequireSession(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		cookie, err := c.Cookie(SessionCookie)
		if err != nil || cookie.Value == "" {
			return errUnauthenticated
		}

		ctx := c.Request().Context()
		session, err := h.queries.GetActiveSession(ctx, hashSessionToken(cookie.Value))
		if errors.Is(err, pgx.ErrNoRows) {
			return errUnauthenticated
		}
		if err != nil {
			return err
		}

		user, err := h.queries.GetUserByID(ctx, session.UserID)
		if err != nil {
			return err
		}
		if user.Status != userStatusActive {
			return errUnauthenticated
		}

		membership, err := h.queries.GetPrimaryMembership(ctx, user.ID)
		if errors.Is(err, pgx.ErrNoRows) {
			return errNoOrganization
		}
		if err != nil {
			return err
		}

		c.Set(principalKey, &Principal{User: user, SessionID: session.ID, Membership: membership})
		return next(c)
	}
}

// PrincipalFrom returns the Principal stored by RequireSession, or nil on
// routes without RequireSession.
func PrincipalFrom(c echo.Context) *Principal {
	p, _ := c.Get(principalKey).(*Principal)
	return p
}
