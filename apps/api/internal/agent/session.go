package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/your-org/unified-server/apps/api/internal/store"
	"github.com/your-org/unified-server/packages/protocol"
)

const (
	helloTimeout        = 10 * time.Second
	writeTimeout        = 10 * time.Second
	serverStatusOnline  = "ONLINE"
	messagesPerSecond   = 10
	messageBurst        = 50
	statusUpdateTimeout = 5 * time.Second
	// maxPendingOps bounds operations in flight on one connection.
	maxPendingOps = 32
	// resultReadLimit is the read limit once the session is open: operation
	// results (for example logs) are larger than other messages.
	resultReadLimit = 4 << 20
)

var errTooManyOperations = errors.New("too many operations in flight for this agent")

// session is one Agent's persistent WebSocket connection.
type session struct {
	serverID uuid.UUID
	agentID  uuid.UUID
	conn     *websocket.Conn

	writeMu   sync.Mutex
	done      chan struct{}
	closeOnce sync.Once

	// pending maps operation IDs to the caller waiting for the final status.
	pendingMu sync.Mutex
	pending   map[string]chan protocol.OperationStatusReport
}

// errSessionClosed is returned to callers whose operation was in flight
// when the connection ended.
var errSessionClosed = errors.New("agent disconnected")

// execute sends op and waits for its final status (SUCCEEDED, FAILED, or
// CANCELLED), until ctx ends or the session closes.
func (s *session) execute(ctx context.Context, op protocol.Operation) (protocol.OperationStatusReport, error) {
	ch := make(chan protocol.OperationStatusReport, 1)
	s.pendingMu.Lock()
	if s.pending == nil {
		s.pending = make(map[string]chan protocol.OperationStatusReport)
	}
	if len(s.pending) >= maxPendingOps {
		s.pendingMu.Unlock()
		return protocol.OperationStatusReport{}, errTooManyOperations
	}
	s.pending[op.OperationID] = ch
	s.pendingMu.Unlock()
	defer func() {
		s.pendingMu.Lock()
		delete(s.pending, op.OperationID)
		s.pendingMu.Unlock()
	}()

	if err := s.send(ctx, protocol.TypeOperationExecute, op, ""); err != nil {
		return protocol.OperationStatusReport{}, err
	}
	select {
	case report := <-ch:
		return report, nil
	case <-s.done:
		return protocol.OperationStatusReport{}, errSessionClosed
	case <-ctx.Done():
		return protocol.OperationStatusReport{}, ctx.Err()
	}
}

// deliver hands a final status to the waiting caller. It reports false for
// unknown operation IDs.
func (s *session) deliver(report protocol.OperationStatusReport) bool {
	s.pendingMu.Lock()
	ch, ok := s.pending[report.OperationID]
	s.pendingMu.Unlock()
	if ok {
		select {
		case ch <- report:
		default: // A duplicate final status; the first one wins.
		}
	}
	return ok
}

func isFinal(status protocol.OperationStatus) bool {
	switch status {
	case protocol.StatusSucceeded, protocol.StatusFailed, protocol.StatusCancelled:
		return true
	}
	return false
}

// close ends the session. It does not block: the WebSocket close handshake
// runs in the background.
func (s *session) close(reason string) {
	s.closeOnce.Do(func() {
		close(s.done)
		if s.conn != nil {
			go s.conn.Close(websocket.StatusPolicyViolation, reason)
		}
	})
}

func (s *session) send(ctx context.Context, msgType string, payload any, correlationID string) error {
	env, err := protocol.NewEnvelope(msgType, payload, correlationID)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return s.conn.Write(ctx, websocket.MessageText, raw)
}

// connect upgrades an authenticated Agent to its persistent WebSocket
// (spec 7.1). The Agent sends agent.hello first, then heartbeats; the
// Control Plane sends operations over the same connection.
func (g *Gateway) connect(w http.ResponseWriter, r *http.Request) {
	ident, ok := g.authenticate(w, r)
	if !ok {
		return
	}
	if !g.agentLimiter.allow(ident.serverID.String()) {
		writeGatewayError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many connection attempts")
		return
	}

	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		g.logger.Warn("agent websocket upgrade failed", "server_id", ident.serverID, "error", err)
		return
	}
	conn.SetReadLimit(protocol.MaxMessageBytes)

	s := &session{serverID: ident.serverID, agentID: ident.agentID, conn: conn, done: make(chan struct{})}
	if replaced := g.hub.add(s); replaced != nil {
		replaced.close("replaced by a new connection")
	}

	// session.close sends a close frame, which ends the read in serve. The
	// context is deliberately not cancelled there: a cancelled read drops the
	// connection before the Agent receives the close reason.
	err = g.serve(r.Context(), s, ident, remoteIP(r))
	s.close("session ended")
	if g.hub.remove(s) {
		g.markDisconnected(s)
	}
	switch {
	case err == nil, errors.Is(err, context.Canceled), websocket.CloseStatus(err) != -1:
		g.logger.Info("agent disconnected", "server_id", s.serverID)
	default:
		g.logger.Warn("agent disconnected", "server_id", s.serverID, "error", err)
	}
}

func (g *Gateway) serve(ctx context.Context, s *session, ident identity, ip string) error {
	helloCtx, cancelHello := context.WithTimeout(ctx, helloTimeout)
	env, err := readEnvelope(helloCtx, s.conn)
	cancelHello()
	if err != nil {
		return fmt.Errorf("read hello: %w", err)
	}
	if env.Type != protocol.TypeAgentHello {
		return fmt.Errorf("first message is %q, want %s", env.Type, protocol.TypeAgentHello)
	}
	var hello protocol.AgentHello
	if err := env.Decode(&hello); err != nil {
		return err
	}

	if err := g.queries.UpdateServerFacts(ctx, factsParams(s.serverID, cleanFacts(hello.Host), ip)); err != nil {
		return err
	}
	if err := g.queries.MarkAgentConnected(ctx, store.MarkAgentConnectedParams{
		ID:      s.agentID,
		Version: optional(sanitize(hello.AgentVersion, 50)),
	}); err != nil {
		return err
	}
	if err := g.queries.SetServerStatus(ctx, store.SetServerStatusParams{ID: s.serverID, Status: serverStatusOnline}); err != nil {
		return err
	}
	if err := s.send(ctx, protocol.TypeGatewayWelcome, protocol.GatewayWelcome{
		ServerID:                 s.serverID.String(),
		HeartbeatIntervalSeconds: int(protocol.HeartbeatInterval / time.Second),
	}, env.MessageID); err != nil {
		return err
	}
	g.logger.Info("agent connected", "server_id", s.serverID, "agent_version", hello.AgentVersion, "ip", ip)
	s.conn.SetReadLimit(resultReadLimit)

	limiter := rate.NewLimiter(messagesPerSecond, messageBurst)
	for {
		env, err := readEnvelope(ctx, s.conn)
		if err != nil {
			return err
		}
		if !limiter.Allow() {
			return errors.New("message rate limit exceeded")
		}
		if time.Now().After(ident.notAfter) {
			return errors.New("client certificate expired during the session")
		}
		switch env.Type {
		case protocol.TypeAgentHeartbeat:
			var hb protocol.Heartbeat
			if err := env.Decode(&hb); err != nil {
				return err
			}
			if err := g.queries.TouchAgent(ctx, s.agentID); err != nil {
				return err
			}
			// The sweeper may have marked the server offline during a network hiccup.
			if err := g.queries.SetServerStatus(ctx, store.SetServerStatusParams{ID: s.serverID, Status: serverStatusOnline}); err != nil {
				return err
			}
			if !hb.DockerAvailable {
				g.logger.Warn("agent reports Docker unavailable", "server_id", s.serverID)
			}
		case protocol.TypeOperationStatus:
			var report protocol.OperationStatusReport
			if err := env.Decode(&report); err != nil {
				return err
			}
			if isFinal(report.Status) && !s.deliver(report) {
				g.logger.Warn("status for an unknown or abandoned operation", "server_id", s.serverID, "operation_id", report.OperationID)
			}
		default:
			g.logger.Warn("unexpected message from agent", "server_id", s.serverID, "type", env.Type)
		}
	}
}

// markDisconnected records that the server's last connection ended. It uses
// a fresh context because the request context is already cancelled.
func (g *Gateway) markDisconnected(s *session) {
	ctx, cancel := context.WithTimeout(context.Background(), statusUpdateTimeout)
	defer cancel()
	if err := g.queries.MarkAgentDisconnected(ctx, s.agentID); err != nil {
		g.logger.Error("mark agent disconnected", "server_id", s.serverID, "error", err)
	}
	if err := g.queries.SetServerStatus(ctx, store.SetServerStatusParams{ID: s.serverID, Status: serverStatusOffline}); err != nil {
		g.logger.Error("mark server offline", "server_id", s.serverID, "error", err)
	}
}

func readEnvelope(ctx context.Context, conn *websocket.Conn) (protocol.Envelope, error) {
	typ, data, err := conn.Read(ctx)
	if err != nil {
		return protocol.Envelope{}, err
	}
	if typ != websocket.MessageText {
		return protocol.Envelope{}, errors.New("binary messages are not supported")
	}
	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return protocol.Envelope{}, fmt.Errorf("decode envelope: %w", err)
	}
	if err := env.Validate(time.Now()); err != nil {
		return protocol.Envelope{}, err
	}
	return env, nil
}
