// Package agent handles Agent registration, the Agent Gateway (the mTLS
// listener for Agents, spec 7.1), connections, heartbeats, and revocation.
package agent

import (
	"context"
	"errors"
	"sync"

	"github.com/google/uuid"

	"github.com/your-org/unified-server/packages/protocol"
)

// Hub tracks the live connection of each server. A server has at most one:
// a new connection replaces the previous one.
type Hub struct {
	mu    sync.Mutex
	conns map[uuid.UUID]*session
}

// NewHub creates an empty Hub.
func NewHub() *Hub {
	return &Hub{conns: make(map[uuid.UUID]*session)}
}

// add registers s and returns the session it replaces, if any.
func (h *Hub) add(s *session) (replaced *session) {
	h.mu.Lock()
	defer h.mu.Unlock()
	replaced = h.conns[s.serverID]
	h.conns[s.serverID] = s
	return replaced
}

// remove unregisters s. It reports false when s was already replaced by a
// newer connection, in which case the server is still connected.
func (h *Hub) remove(s *session) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.conns[s.serverID] != s {
		return false
	}
	delete(h.conns, s.serverID)
	return true
}

// Disconnect closes the live connection of serverID, if any. It is used when
// an Agent is revoked or its server deleted.
func (h *Hub) Disconnect(serverID uuid.UUID) {
	h.mu.Lock()
	s := h.conns[serverID]
	h.mu.Unlock()
	if s != nil {
		s.close("disconnected by the Control Plane")
	}
}

// Connected reports whether serverID has a live connection.
func (h *Hub) Connected(serverID uuid.UUID) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	_, ok := h.conns[serverID]
	return ok
}

// ErrNotConnected means the server has no live Agent connection.
var ErrNotConnected = errors.New("agent not connected")

// execute sends op to the server's Agent and waits for its final status.
func (h *Hub) execute(ctx context.Context, serverID uuid.UUID, op protocol.Operation) (protocol.OperationStatusReport, error) {
	h.mu.Lock()
	s := h.conns[serverID]
	h.mu.Unlock()
	if s == nil {
		return protocol.OperationStatusReport{}, ErrNotConnected
	}
	return s.execute(ctx, op)
}
