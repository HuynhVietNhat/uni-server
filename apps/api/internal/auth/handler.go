package auth

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/your-org/unified-server/apps/api/internal/iam"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/apps/api/internal/platform/slug"
	"github.com/your-org/unified-server/apps/api/internal/store"
)

const userStatusActive = "ACTIVE"

// Options configures a Handler.
type Options struct {
	SessionTTL    time.Duration
	SecureCookies bool
}

// Handler serves first-administrator setup and authentication (spec 6.1).
type Handler struct {
	db            *pgxpool.Pool
	queries       *store.Queries
	sessionTTL    time.Duration
	secureCookies bool
	emailThrottle *LoginThrottle
	ipThrottle    *LoginThrottle
}

// NewHandler creates a Handler. Failed logins are limited to 5 per email and
// 20 per client IP within 15 minutes.
func NewHandler(db *pgxpool.Pool, opts Options) *Handler {
	return &Handler{
		db:            db,
		queries:       store.New(db),
		sessionTTL:    opts.SessionTTL,
		secureCookies: opts.SecureCookies,
		emailThrottle: NewLoginThrottle(5, 15*time.Minute),
		ipThrottle:    NewLoginThrottle(20, 15*time.Minute),
	}
}

// Register mounts the endpoints on the /api/v1 group.
func (h *Handler) Register(api *echo.Group) {
	api.GET("/setup", h.setupStatus)
	api.POST("/setup", h.setup)
	api.GET("/auth/csrf", h.csrfToken)
	api.POST("/auth/login", h.login)
	api.POST("/auth/logout", h.logout, h.RequireSession)
	api.GET("/auth/me", h.me, h.RequireSession)
}

type setupRequest struct {
	Email            string `json:"email"`
	Password         string `json:"password"`
	DisplayName      string `json:"display_name"`
	OrganizationName string `json:"organization_name"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type meResponse struct {
	User         userDTO         `json:"user"`
	Organization organizationDTO `json:"organization"`
	Role         string          `json:"role"`
}

type userDTO struct {
	ID          uuid.UUID  `json:"id"`
	Email       string     `json:"email"`
	DisplayName *string    `json:"display_name"`
	LastLoginAt *time.Time `json:"last_login_at"`
}

type organizationDTO struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Slug string    `json:"slug"`
}

// setupStatus tells the dashboard whether to show the setup page.
func (h *Handler) setupStatus(c echo.Context) error {
	count, err := h.queries.CountUsers(c.Request().Context())
	if err != nil {
		return err
	}
	return httpx.Data(c, http.StatusOK, map[string]bool{"required": count == 0})
}

// setup creates the default organization and its first administrator, then
// signs the administrator in. It only works while no users exist, so there
// are never default credentials (spec 12.2).
func (h *Handler) setup(c echo.Context) error {
	var req setupRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	if fields := validateSetup(req); len(fields) > 0 {
		return httpx.Invalid(fields)
	}
	orgName := strings.TrimSpace(req.OrganizationName)
	if orgName == "" {
		orgName = "Default"
	}
	orgSlug := slug.Make(orgName, maxOrgSlugLength)
	if orgSlug == "" {
		orgSlug = "default"
	}

	// Hash before opening the transaction: Argon2id is deliberately slow.
	hash, err := HashPassword(req.Password)
	if err != nil {
		return err
	}

	ctx := c.Request().Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	q := h.queries.WithTx(tx)
	// The advisory lock serializes concurrent setup requests, so two requests
	// cannot both see zero users and create two owners.
	if err := q.LockSetup(ctx); err != nil {
		return err
	}
	count, err := q.CountUsers(ctx)
	if err != nil {
		return err
	}
	if count > 0 {
		return httpx.NewError(http.StatusConflict, "SETUP_COMPLETED", "Setup has already been completed")
	}

	org, err := q.CreateOrganization(ctx, store.CreateOrganizationParams{Name: orgName, Slug: orgSlug})
	if err != nil {
		return err
	}
	user, err := q.CreateUser(ctx, store.CreateUserParams{
		Email:        normalizeEmail(req.Email),
		PasswordHash: hash,
		DisplayName:  optionalString(req.DisplayName),
	})
	if err != nil {
		return err
	}
	if err := q.AddOrganizationMember(ctx, store.AddOrganizationMemberParams{
		OrganizationID: org.ID,
		UserID:         user.ID,
		Role:           string(iam.RoleOwner),
	}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}

	if err := h.startSession(c, user.ID); err != nil {
		return err
	}
	return h.writeMe(c, http.StatusCreated, user)
}

// csrfToken returns the CSRF token that the CSRF middleware has just set in
// the cookie, so the dashboard can send it in the X-CSRF-Token header.
func (h *Handler) csrfToken(c echo.Context) error {
	token, _ := c.Get(httpx.CSRFContextKey).(string)
	return httpx.Data(c, http.StatusOK, map[string]string{"csrf_token": token})
}

func (h *Handler) login(c echo.Context) error {
	var req loginRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}
	email := normalizeEmail(req.Email)
	ip := c.RealIP()

	if wait := max(h.emailThrottle.RetryAfter(email), h.ipThrottle.RetryAfter(ip)); wait > 0 {
		return tooManyAttempts(c, wait)
	}

	ctx := c.Request().Context()
	user, err := h.queries.GetUserByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		// Unknown email: spend the same time as a real check so that response
		// timing does not reveal which accounts exist.
		_, _ = VerifyPassword(dummyHash(), req.Password)
		return h.failLogin(email, ip)
	}
	if err != nil {
		return err
	}

	ok, err := VerifyPassword(user.PasswordHash, req.Password)
	if err != nil {
		return err
	}
	if !ok {
		return h.failLogin(email, ip)
	}
	if user.Status != userStatusActive {
		return httpx.NewError(http.StatusForbidden, "ACCOUNT_DISABLED", "This account is disabled")
	}

	h.emailThrottle.Reset(email)
	if err := h.queries.TouchUserLastLogin(ctx, user.ID); err != nil {
		return err
	}
	if err := h.startSession(c, user.ID); err != nil {
		return err
	}
	return h.writeMe(c, http.StatusOK, user)
}

func (h *Handler) logout(c echo.Context) error {
	if cookie, err := c.Cookie(SessionCookie); err == nil {
		if err := h.queries.RevokeSession(c.Request().Context(), hashSessionToken(cookie.Value)); err != nil {
			return err
		}
	}
	c.SetCookie(clearedSessionCookie(h.secureCookies))
	return c.NoContent(http.StatusNoContent)
}

func (h *Handler) me(c echo.Context) error {
	p := PrincipalFrom(c)
	return httpx.Data(c, http.StatusOK, newMeResponse(p.User, p.Membership))
}

// failLogin records the failure for both throttles and returns the same
// error for an unknown email and a wrong password.
func (h *Handler) failLogin(email, ip string) error {
	h.emailThrottle.RecordFailure(email)
	h.ipThrottle.RecordFailure(ip)
	return httpx.NewError(http.StatusUnauthorized, "INVALID_CREDENTIALS", "Email or password is incorrect")
}

func (h *Handler) startSession(c echo.Context, userID uuid.UUID) error {
	token, tokenHash, err := newSessionToken()
	if err != nil {
		return err
	}
	expires := time.Now().Add(h.sessionTTL)
	if _, err := h.queries.CreateSession(c.Request().Context(), store.CreateSessionParams{
		UserID:    userID,
		TokenHash: tokenHash,
		IpAddress: c.RealIP(),
		UserAgent: optionalString(c.Request().UserAgent()),
		ExpiresAt: expires,
	}); err != nil {
		return err
	}
	c.SetCookie(sessionCookie(token, expires, h.secureCookies))
	return nil
}

func (h *Handler) writeMe(c echo.Context, status int, user store.User) error {
	m, err := h.queries.GetPrimaryMembership(c.Request().Context(), user.ID)
	if err != nil {
		return err
	}
	return httpx.Data(c, status, newMeResponse(user, m))
}

func newMeResponse(user store.User, m store.GetPrimaryMembershipRow) meResponse {
	return meResponse{
		User:         toUserDTO(user),
		Organization: organizationDTO{ID: m.OrganizationID, Name: m.OrganizationName, Slug: m.OrganizationSlug},
		Role:         m.Role,
	}
}

func toUserDTO(u store.User) userDTO {
	return userDTO{ID: u.ID, Email: u.Email, DisplayName: u.DisplayName, LastLoginAt: u.LastLoginAt}
}

func tooManyAttempts(c echo.Context, wait time.Duration) error {
	seconds := int((wait + time.Second - 1) / time.Second)
	c.Response().Header().Set("Retry-After", strconv.Itoa(seconds))
	return httpx.NewError(http.StatusTooManyRequests, "TOO_MANY_LOGIN_ATTEMPTS", "Too many failed login attempts, try again later")
}
