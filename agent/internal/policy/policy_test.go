package policy

import (
	"os"
	"path/filepath"
	"testing"
)

func write(t *testing.T, content string) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "policy.yaml")
	if err := os.WriteFile(file, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestMissingFileIsMostRestrictive(t *testing.T) {
	l, err := Load(filepath.Join(t.TempDir(), "none.yaml"))
	if err != nil || l.Source != "default" || l.Policy.AllowPrivileged || len(l.Policy.AllowedBindMountPrefixes) != 0 {
		t.Errorf("Load = %+v, %v", l, err)
	}
}

func TestCommentOnlyFileIsDefault(t *testing.T) {
	l, err := Load(write(t, "# nothing allowed\n"))
	if err != nil || l.Policy.AllowPrivileged {
		t.Errorf("Load = %+v, %v", l, err)
	}
}

func TestLoadFile(t *testing.T) {
	l, err := Load(write(t, "allow_host_network: true\nallowed_bind_mount_prefixes: [/srv/data]\n"))
	if err != nil || !l.Policy.AllowHostNetwork || l.Policy.AllowedBindMountPrefixes[0] != "/srv/data" {
		t.Errorf("Load = %+v, %v", l, err)
	}
}

func TestInvalidPoliciesAreRejected(t *testing.T) {
	for _, content := range []string{
		"allow_privilegd: true\n", // typo must not be ignored
		"allowed_bind_mount_prefixes: [/]\n",
		"allowed_bind_mount_prefixes: [relative/path]\n",
		"allowed_bind_mount_prefixes: [/srv/../etc]\n",
		"allowed_capabilities: [SYS_ADMIN]\n",
	} {
		if _, err := Load(write(t, content)); err == nil {
			t.Errorf("policy %q was accepted", content)
		}
	}
}
