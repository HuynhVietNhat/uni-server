package auth

import (
	"net/http"
	"testing"
	"time"
)

func TestNewSessionToken(t *testing.T) {
	token, hash, err := newSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if len(token) != 43 {
		t.Errorf("token length = %d, want 43 (32 random bytes, base64url)", len(token))
	}
	if hash != hashSessionToken(token) {
		t.Error("returned hash does not match hashSessionToken(token)")
	}
	if hash == token {
		t.Error("hash equals the token")
	}

	other, _, err := newSessionToken()
	if err != nil {
		t.Fatal(err)
	}
	if other == token {
		t.Error("two tokens are identical")
	}
}

func TestSessionCookieAttributes(t *testing.T) {
	c := sessionCookie("token", time.Now().Add(time.Hour), true)
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" {
		t.Errorf("unexpected session cookie attributes: %+v", c)
	}

	cleared := clearedSessionCookie(false)
	if cleared.MaxAge >= 0 || cleared.Value != "" || !cleared.HttpOnly {
		t.Errorf("cleared cookie does not delete the session cookie: %+v", cleared)
	}
}
