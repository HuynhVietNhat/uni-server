package iam

import (
	"net/http"
	"slices"

	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
)

// Role is an organization role (spec 12.3). Project-level roles from
// role_bindings use the same values (feature 8b).
type Role string

const (
	RoleOwner     Role = "OWNER"
	RoleAdmin     Role = "ADMIN"
	RoleDeveloper Role = "DEVELOPER"
	RoleOperator  Role = "OPERATOR"
	RoleViewer    Role = "VIEWER"
)

// Action is an operation that handlers check before performing it.
type Action string

const (
	ActionProjectView   Action = "project.view"
	ActionProjectCreate Action = "project.create"
	ActionProjectUpdate Action = "project.update"
	ActionProjectDelete Action = "project.delete"

	ActionServerView   Action = "server.view"
	ActionServerCreate Action = "server.create"
	ActionServerUpdate Action = "server.update"
	ActionServerDelete Action = "server.delete"

	// ActionAgentInstall issues a one-time registration token for a server.
	ActionAgentInstall Action = "agent.install"
	ActionAgentRevoke  Action = "agent.revoke"

	// ActionServerRuntimeView reads a server's Docker state: engine info,
	// containers, networks.
	ActionServerRuntimeView Action = "server.runtime.view"
	// ActionContainerLogsView reads container output, which can contain
	// secrets, so Viewers may not (spec 16, Phase 3: a Viewer cannot read secret values).
	ActionContainerLogsView Action = "container.logs.view"
)

// permissions is the permission matrix: the roles allowed to perform each
// action. It is the single place to read or change who may do what.
var permissions = map[Action][]Role{
	ActionProjectView:   {RoleOwner, RoleAdmin, RoleDeveloper, RoleOperator, RoleViewer},
	ActionProjectCreate: {RoleOwner, RoleAdmin},
	ActionProjectUpdate: {RoleOwner, RoleAdmin},
	ActionProjectDelete: {RoleOwner, RoleAdmin},

	// Spec 12.3: Admins manage servers; everyone else may only view them.
	ActionServerView:   {RoleOwner, RoleAdmin, RoleDeveloper, RoleOperator, RoleViewer},
	ActionServerCreate: {RoleOwner, RoleAdmin},
	ActionServerUpdate: {RoleOwner, RoleAdmin},
	ActionServerDelete: {RoleOwner, RoleAdmin},
	ActionAgentInstall: {RoleOwner, RoleAdmin},
	ActionAgentRevoke:  {RoleOwner, RoleAdmin},

	ActionServerRuntimeView: {RoleOwner, RoleAdmin, RoleDeveloper, RoleOperator, RoleViewer},
	ActionContainerLogsView: {RoleOwner, RoleAdmin, RoleDeveloper, RoleOperator},
}

// Can reports whether role may perform action. Unknown roles and unknown
// actions are denied.
func Can(role Role, action Action) bool {
	return slices.Contains(permissions[action], role)
}

// Check returns a 403 FORBIDDEN API error unless role may perform action.
func Check(role Role, action Action) error {
	if Can(role, action) {
		return nil
	}
	return httpx.NewError(http.StatusForbidden, "FORBIDDEN", "You do not have permission to perform this action")
}
