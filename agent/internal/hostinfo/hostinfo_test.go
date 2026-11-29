package hostinfo

import "testing"

func TestParseOSRelease(t *testing.T) {
	ubuntu := []byte("NAME=\"Ubuntu\"\nVERSION_ID=\"24.04\"\nPRETTY_NAME=\"Ubuntu 24.04.1 LTS\"\n")
	if got := parseOSRelease(ubuntu); got != "Ubuntu 24.04.1 LTS" {
		t.Errorf("parseOSRelease(ubuntu) = %q", got)
	}
	if got := parseOSRelease([]byte("NAME=Debian\nVERSION_ID=12\n")); got != "Debian 12" {
		t.Errorf("parseOSRelease(no PRETTY_NAME) = %q", got)
	}
}
