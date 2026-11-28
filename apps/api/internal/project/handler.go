package project

import (
	"errors"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v4"

	"github.com/your-org/unified-server/apps/api/internal/auth"
	"github.com/your-org/unified-server/apps/api/internal/iam"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/apps/api/internal/store"
)

// PostgreSQL error codes: https://www.postgresql.org/docs/current/errcodes-appendix.html
const (
	pgUniqueViolation     = "23505"
	pgForeignKeyViolation = "23503"
)

const resourceTypeProject = "PROJECT"

var errNotFound = httpx.NewError(http.StatusNotFound, "PROJECT_NOT_FOUND", "Project not found")

// Handler serves the project endpoints (spec 6.4).
type Handler struct {
	db      *pgxpool.Pool
	queries *store.Queries
}

// NewHandler creates a Handler.
func NewHandler(db *pgxpool.Pool) *Handler {
	return &Handler{db: db, queries: store.New(db)}
}

// Register mounts the endpoints under /api/v1/projects. requireSession
// authenticates every request.
func (h *Handler) Register(api *echo.Group, requireSession echo.MiddlewareFunc) {
	g := api.Group("/projects", requireSession)
	g.GET("", h.list)
	g.POST("", h.create)
	g.GET("/:id", h.get)
	g.PATCH("/:id", h.update)
	g.DELETE("/:id", h.remove)
}

type projectDTO struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	Slug        string    `json:"slug"`
	Description *string   `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

type createRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// updateRequest uses pointers: a field that is absent (or null) keeps its
// current value.
type updateRequest struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

type pageMeta struct {
	Limit   int  `json:"limit"`
	Offset  int  `json:"offset"`
	HasMore bool `json:"has_more"`
}

func (h *Handler) list(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	if err := iam.Check(p.Role(), iam.ActionProjectView); err != nil {
		return err
	}
	limit, offset, problem := parsePage(c.QueryParam("limit"), c.QueryParam("offset"))
	if problem != "" {
		return httpx.NewError(http.StatusBadRequest, "INVALID_PAGINATION", problem)
	}

	// Fetch one extra row to learn whether another page exists.
	rows, err := h.queries.ListProjects(c.Request().Context(), store.ListProjectsParams{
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

	items := make([]projectDTO, 0, len(rows))
	for _, row := range rows {
		items = append(items, toDTO(row))
	}
	return httpx.DataWithMeta(c, http.StatusOK, items, pageMeta{Limit: limit, Offset: offset, HasMore: hasMore})
}

func (h *Handler) create(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	if err := iam.Check(p.Role(), iam.ActionProjectCreate); err != nil {
		return err
	}
	var req createRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}

	fields := map[string]string{}
	name, projectSlug, problem := validateName(req.Name)
	if problem != "" {
		fields["name"] = problem
	}
	description, problem := validateDescription(req.Description)
	if problem != "" {
		fields["description"] = problem
	}
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}

	created, err := h.queries.CreateProject(c.Request().Context(), store.CreateProjectParams{
		OrganizationID: p.OrganizationID(),
		Name:           name,
		Slug:           projectSlug,
		Description:    description,
	})
	if isPgError(err, pgUniqueViolation) {
		return httpx.NewError(http.StatusConflict, "PROJECT_SLUG_TAKEN",
			"A project with the same slug already exists, choose a different name")
	}
	if err != nil {
		return err
	}
	return httpx.Data(c, http.StatusCreated, toDTO(created))
}

func (h *Handler) get(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	current, err := h.load(c, p)
	if err != nil {
		return err
	}
	if err := iam.Check(p.Role(), iam.ActionProjectView); err != nil {
		return errNotFound // Do not reveal projects the user may not see.
	}
	return httpx.Data(c, http.StatusOK, toDTO(current))
}

func (h *Handler) update(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	current, err := h.load(c, p)
	if err != nil {
		return err
	}
	if err := iam.Check(p.Role(), iam.ActionProjectUpdate); err != nil {
		return err
	}
	var req updateRequest
	if err := httpx.BindJSON(c, &req); err != nil {
		return err
	}

	// The slug never changes, so links keep working after a rename.
	name, description := current.Name, current.Description
	fields := map[string]string{}
	if req.Name != nil {
		clean, _, problem := validateName(*req.Name)
		if problem != "" {
			fields["name"] = problem
		}
		name = clean
	}
	if req.Description != nil {
		clean, problem := validateDescription(*req.Description)
		if problem != "" {
			fields["description"] = problem
		}
		description = clean
	}
	if len(fields) > 0 {
		return httpx.Invalid(fields)
	}

	updated, err := h.queries.UpdateProject(c.Request().Context(), store.UpdateProjectParams{
		Name:           name,
		Description:    description,
		ID:             current.ID,
		OrganizationID: current.OrganizationID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return errNotFound // Deleted in the meantime.
	}
	if err != nil {
		return err
	}
	return httpx.Data(c, http.StatusOK, toDTO(updated))
}

func (h *Handler) remove(c echo.Context) error {
	p := auth.PrincipalFrom(c)
	current, err := h.load(c, p)
	if err != nil {
		return err
	}
	if err := iam.Check(p.Role(), iam.ActionProjectDelete); err != nil {
		return err
	}

	ctx := c.Request().Context()
	tx, err := h.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	q := h.queries.WithTx(tx)
	if err := q.DeleteRoleBindingsForResource(ctx, store.DeleteRoleBindingsForResourceParams{
		ResourceType: resourceTypeProject,
		ResourceID:   current.ID,
	}); err != nil {
		return err
	}
	deleted, err := q.DeleteProject(ctx, store.DeleteProjectParams{ID: current.ID, OrganizationID: current.OrganizationID})
	if isPgError(err, pgForeignKeyViolation) {
		return httpx.NewError(http.StatusConflict, "PROJECT_NOT_EMPTY", "Delete the project's applications first")
	}
	if err != nil {
		return err
	}
	if deleted == 0 {
		return errNotFound
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// load returns the project named in the path if it belongs to the user's
// organization. Malformed IDs, unknown IDs, and other organizations'
// projects all get the same 404.
func (h *Handler) load(c echo.Context, p *auth.Principal) (store.Project, error) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return store.Project{}, errNotFound
	}
	project, err := h.queries.GetProject(c.Request().Context(), store.GetProjectParams{
		ID:             id,
		OrganizationID: p.OrganizationID(),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Project{}, errNotFound
	}
	return project, err
}

func toDTO(p store.Project) projectDTO {
	return projectDTO{ID: p.ID, Name: p.Name, Slug: p.Slug, Description: p.Description, CreatedAt: p.CreatedAt}
}

func isPgError(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
}
