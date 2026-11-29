// Package transport maintains the outbound mTLS WebSocket connection to the
// Control Plane (spec 7.1, 7.7): hello, heartbeats, operations, reconnect
// with exponential backoff and jitter, and certificate renewal.
package transport

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/your-org/unified-server/agent/internal/config"
	"github.com/your-org/unified-server/agent/internal/docker"
	"github.com/your-org/unified-server/agent/internal/hostinfo"
	"github.com/your-org/unified-server/agent/internal/operations"
	"github.com/your-org/unified-server/agent/internal/policy"
	"github.com/your-org/unified-server/agent/internal/registration"
	"github.com/your-org/unified-server/agent/internal/security"
	"github.com/your-org/unified-server/packages/protocol"
)

const (
	minBackoff = time.Second
	maxBackoff = time.Minute
	// permanentBackoff is used after errors an operator must fix (revoked
	// Agent, superseded certificate): keep trying, but rarely.
	permanentBackoff = 5 * time.Minute
	// A session that lasted this long resets the backoff.
	stableSession = time.Minute
	writeTimeout  = 10 * time.Second
	// maxConcurrentOps bounds operations running at the same time.
	maxConcurrentOps = 8
)

// errRenewed ends a session so that the next one uses the new certificate.
var errRenewed = errors.New("certificate renewed")

// Agent runs the connection loop.
type Agent struct {
	cfg     config.Config
	store   *security.Store
	docker  *docker.Client
	version string
	logger  *slog.Logger
	// handlers are the operations this Agent version implements.
	handlers map[protocol.OperationType]operations.Handler
}

// New creates an Agent. pol is the local deployment policy loaded at startup.
func New(cfg config.Config, store *security.Store, d *docker.Client, pol policy.Loaded, version string, logger *slog.Logger) *Agent {
	a := &Agent{cfg: cfg, store: store, docker: d, version: version, logger: logger}
	a.handlers = map[protocol.OperationType]operations.Handler{
		protocol.OpServerInfo: func(ctx context.Context, _ json.RawMessage) (any, error) {
			return hostinfo.Collect(ctx, a.docker), nil
		},
		protocol.OpDockerInfo: func(ctx context.Context, _ json.RawMessage) (any, error) {
			return a.docker.Info(ctx)
		},
		protocol.OpDockerListContainers: func(ctx context.Context, payload json.RawMessage) (any, error) {
			var req protocol.ListContainersRequest
			if err := operations.Decode(payload, &req); err != nil {
				return nil, err
			}
			containers, err := a.docker.ListContainers(ctx, req.All)
			return protocol.ListContainersResult{Containers: containers}, err
		},
		protocol.OpDockerListNetworks: func(ctx context.Context, _ json.RawMessage) (any, error) {
			networks, err := a.docker.ListNetworks(ctx)
			return protocol.ListNetworksResult{Networks: networks}, err
		},
		protocol.OpContainerLogs: func(ctx context.Context, payload json.RawMessage) (any, error) {
			var req protocol.ContainerLogsRequest
			if err := operations.Decode(payload, &req); err != nil {
				return nil, err
			}
			return a.docker.ContainerLogs(ctx, req)
		},
		protocol.OpPolicyDescribe: func(context.Context, json.RawMessage) (any, error) {
			return pol, nil
		},
	}
	return a
}

// Run connects and reconnects until ctx ends.
func (a *Agent) Run(ctx context.Context) error {
	backoff := minBackoff
	for {
		cert, err := a.store.Load()
		if err != nil {
			return err // Not registered: nothing to retry.
		}
		if time.Now().After(security.RenewAt(cert.Leaf)) {
			if err := a.renew(ctx, cert); err != nil {
				a.logger.Error("certificate renewal failed", "error", err, "expires_at", cert.Leaf.NotAfter)
			}
			if cert, err = a.store.Load(); err != nil {
				return err
			}
		}

		started := time.Now()
		err = a.session(ctx, cert)
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, errRenewed) {
			backoff = minBackoff
			continue
		}

		wait := backoff
		if gwErr, ok := registration.AsGatewayError(err); ok && gwErr.Permanent() {
			a.logger.Error("the Control Plane rejected this Agent; an administrator must act",
				"code", gwErr.Code, "message", gwErr.Message)
			wait = permanentBackoff
		} else {
			a.logger.Warn("disconnected from the Control Plane", "error", err)
		}
		if time.Since(started) > stableSession {
			backoff = minBackoff
		} else {
			backoff = min(backoff*2, maxBackoff)
		}
		// Full jitter avoids reconnect storms after a Control Plane restart.
		wait = wait/2 + rand.N(wait/2+1)
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(wait):
		}
	}
}

func (a *Agent) renew(ctx context.Context, cert tls.Certificate) error {
	resp, err := registration.Renew(ctx, a.cfg, a.store, cert)
	if err != nil {
		return err
	}
	a.logger.Info("certificate renewed", "expires_at", resp.ExpiresAt)
	return nil
}

// session runs one connection until it fails, ctx ends, or the certificate
// is renewed.
func (a *Agent) session(ctx context.Context, cert tls.Certificate) error {
	client, err := registration.HTTPClient(a.cfg, &cert)
	if err != nil {
		return err
	}
	client.Timeout = 0 // The WebSocket outlives any request timeout.

	dialCtx, cancelDial := context.WithTimeout(ctx, 30*time.Second)
	conn, resp, err := websocket.Dial(dialCtx, toWebSocketURL(a.cfg.ControlPlaneURL)+protocol.PathConnect, &websocket.DialOptions{
		HTTPClient: client,
		HTTPHeader: http.Header{protocol.HeaderProtocolVersion: []string{protocol.Version}},
	})
	cancelDial()
	if err != nil {
		if resp != nil && resp.StatusCode != http.StatusSwitchingProtocols {
			return registration.ErrorFromResponse(resp)
		}
		return fmt.Errorf("connect: %w", err)
	}
	defer conn.CloseNow()
	conn.SetReadLimit(protocol.MaxMessageBytes)

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	w := &writer{conn: conn}

	facts := hostinfo.Collect(ctx, a.docker)
	if err := w.send(ctx, protocol.TypeAgentHello, protocol.AgentHello{AgentVersion: a.version, Host: facts}, ""); err != nil {
		return err
	}
	welcome, err := read(ctx, conn)
	if err != nil {
		return fmt.Errorf("read welcome: %w", err)
	}
	var wel protocol.GatewayWelcome
	if welcome.Type != protocol.TypeGatewayWelcome || welcome.Decode(&wel) != nil {
		return fmt.Errorf("unexpected first message %q", welcome.Type)
	}
	a.logger.Info("connected to the Control Plane", "server_id", wel.ServerID, "docker_version", facts.DockerVersion)

	interval := protocol.HeartbeatInterval
	if wel.HeartbeatIntervalSeconds > 0 {
		interval = time.Duration(wel.HeartbeatIntervalSeconds) * time.Second
	}
	var renewed atomic.Bool
	go a.heartbeat(ctx, cancel, w, interval)
	go a.renewWhenDue(ctx, conn, &renewed, cert)

	dispatcher := operations.NewDispatcher(wel.ServerID, a.handlers)
	// Bound concurrent operations so a burst cannot exhaust the VPS.
	slots := make(chan struct{}, maxConcurrentOps)
	var ops sync.WaitGroup
	defer ops.Wait()
	for {
		env, err := read(ctx, conn)
		if err != nil {
			if renewed.Load() {
				return errRenewed
			}
			if cause := context.Cause(ctx); cause != nil && !errors.Is(cause, context.Canceled) {
				return cause
			}
			return err
		}
		switch env.Type {
		case protocol.TypeOperationExecute:
			var op protocol.Operation
			if err := env.Decode(&op); err != nil {
				a.logger.Warn("rejected malformed operation", "error", err)
				continue
			}
			ops.Add(1)
			go func() {
				defer ops.Done()
				select {
				case slots <- struct{}{}:
				case <-ctx.Done():
					return
				}
				defer func() { <-slots }()
				a.execute(ctx, w, dispatcher, op, env.MessageID)
			}()
		default:
			a.logger.Warn("ignoring unexpected message", "type", env.Type)
		}
	}
}

func (a *Agent) execute(ctx context.Context, w *writer, d *operations.Dispatcher, op protocol.Operation, correlationID string) {
	running := protocol.OperationStatusReport{OperationID: op.OperationID, Status: protocol.StatusRunning}
	_ = w.send(ctx, protocol.TypeOperationStatus, running, correlationID)
	report := d.Execute(ctx, op)
	if report.Error != nil {
		a.logger.Warn("operation failed", "operation_id", op.OperationID, "type", op.Type, "code", report.Error.Code)
	}
	if err := w.send(ctx, protocol.TypeOperationStatus, report, correlationID); err != nil {
		a.logger.Warn("report operation status", "operation_id", op.OperationID, "error", err)
	}
}

func (a *Agent) heartbeat(ctx context.Context, cancel context.CancelCauseFunc, w *writer, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		hb := protocol.Heartbeat{}
		if v, err := a.docker.Version(ctx); err == nil {
			hb.DockerAvailable, hb.DockerVersion = true, v.Version
		}
		if err := w.send(ctx, protocol.TypeAgentHeartbeat, hb, ""); err != nil {
			cancel(fmt.Errorf("send heartbeat: %w", err))
			return
		}
	}
}

// renewWhenDue renews the certificate at two thirds of its lifetime and then
// closes the session normally, so the next connection uses the new
// certificate.
func (a *Agent) renewWhenDue(ctx context.Context, conn *websocket.Conn, renewed *atomic.Bool, cert tls.Certificate) {
	select {
	case <-ctx.Done():
		return
	case <-time.After(time.Until(security.RenewAt(cert.Leaf))):
	}
	for attempt := 0; ; attempt++ {
		if err := a.renew(ctx, cert); err == nil {
			renewed.Store(true)
			_ = conn.Close(websocket.StatusNormalClosure, "certificate renewed")
			return
		} else {
			a.logger.Error("certificate renewal failed, retrying", "error", err, "expires_at", cert.Leaf.NotAfter)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(min(time.Duration(attempt+1)*30*time.Second, 10*time.Minute)):
		}
	}
}

type writer struct {
	mu   sync.Mutex
	conn *websocket.Conn
}

func (w *writer) send(ctx context.Context, msgType string, payload any, correlationID string) error {
	env, err := protocol.NewEnvelope(msgType, payload, correlationID)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, writeTimeout)
	defer cancel()
	return w.conn.Write(ctx, websocket.MessageText, raw)
}

func read(ctx context.Context, conn *websocket.Conn) (protocol.Envelope, error) {
	typ, data, err := conn.Read(ctx)
	if err != nil {
		return protocol.Envelope{}, err
	}
	if typ != websocket.MessageText {
		return protocol.Envelope{}, errors.New("unexpected binary message")
	}
	var env protocol.Envelope
	if err := json.Unmarshal(data, &env); err != nil {
		return protocol.Envelope{}, err
	}
	return env, env.Validate(time.Now())
}

func toWebSocketURL(httpsURL string) string {
	return "wss" + httpsURL[len("https"):]
}
