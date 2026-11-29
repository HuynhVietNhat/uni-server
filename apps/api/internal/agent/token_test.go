package agent

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

func TestRegistrationToken(t *testing.T) {
	token, hash, err := newRegistrationToken()
	if err != nil {
		t.Fatal(err)
	}
	if !validTokenFormat(token) {
		t.Errorf("generated token %q has an invalid format", token)
	}
	if hash != hashToken(token) || strings.Contains(hash, token) {
		t.Error("hash does not match the token, or contains it")
	}
	other, _, _ := newRegistrationToken()
	if other == token {
		t.Error("two tokens are equal")
	}
	for _, bad := range []string{"", "usrt_", token + "x", "usrt_" + strings.Repeat("$", 43), "abcd_" + token[5:]} {
		if validTokenFormat(bad) {
			t.Errorf("validTokenFormat(%q) = true", bad)
		}
	}
}

func TestKeyedLimiter(t *testing.T) {
	l := newKeyedLimiter(rate.Limit(0), 2)
	if !l.allow("a") || !l.allow("a") {
		t.Fatal("burst was not allowed")
	}
	if l.allow("a") {
		t.Error("third request within the burst was allowed")
	}
	if !l.allow("b") {
		t.Error("another key was limited")
	}
}

func TestHubReplacesAndRemoves(t *testing.T) {
	hub := NewHub()
	id := uuid.New()
	first := &session{serverID: id, done: make(chan struct{})}
	second := &session{serverID: id, done: make(chan struct{})}

	if hub.add(first) != nil {
		t.Fatal("first session replaced something")
	}
	if hub.add(second) != first {
		t.Fatal("second session did not replace the first")
	}
	if hub.remove(first) {
		t.Error("removing a replaced session reported the server as disconnected")
	}
	if !hub.Connected(id) {
		t.Error("server is not connected after removing the stale session")
	}
	if !hub.remove(second) || hub.Connected(id) {
		t.Error("removing the current session did not disconnect the server")
	}
}
