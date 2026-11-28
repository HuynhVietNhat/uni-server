package iam

import "testing"

func TestProjectPermissions(t *testing.T) {
	allRoles := []Role{RoleOwner, RoleAdmin, RoleDeveloper, RoleOperator, RoleViewer}
	allowed := map[Action][]Role{
		ActionProjectView:   allRoles,
		ActionProjectCreate: {RoleOwner, RoleAdmin},
		ActionProjectUpdate: {RoleOwner, RoleAdmin},
		ActionProjectDelete: {RoleOwner, RoleAdmin},
	}

	for action, roles := range allowed {
		for _, role := range allRoles {
			want := false
			for _, r := range roles {
				if r == role {
					want = true
				}
			}
			if got := Can(role, action); got != want {
				t.Errorf("Can(%s, %s) = %v, want %v", role, action, got, want)
			}
		}
	}
}

func TestUnknownRoleAndActionAreDenied(t *testing.T) {
	if Can("SUPERUSER", ActionProjectView) {
		t.Error("an unknown role was allowed")
	}
	if Can(RoleOwner, "project.teleport") {
		t.Error("an unknown action was allowed")
	}
}

func TestCheckReturnsForbidden(t *testing.T) {
	if err := Check(RoleOwner, ActionProjectCreate); err != nil {
		t.Errorf("Check(owner, create) = %v, want nil", err)
	}
	if err := Check(RoleViewer, ActionProjectCreate); err == nil {
		t.Error("Check(viewer, create) = nil, want an error")
	}
}
