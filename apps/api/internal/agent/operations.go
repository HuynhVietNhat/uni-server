package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"time"

	"github.com/google/uuid"

	"github.com/your-org/unified-server/apps/api/internal/iam"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/packages/protocol"
)

// Operator is the single authorization layer for operations sent to Agents
// (spec 12.11). Every operation passes it, whoever triggered it; nothing
// else may call Hub.execute. Checks, in order:
//
//  1. Allowlist: the type is in the protocol (7.4). There is no generic command.
//  2. Policy: the principal's role permits the type's action (MVP: organization
//     role; P1 adds environment and server bindings).
//  3. Payload validation: the payload matches the type's schema and limits.
//  4. Idempotency: a unique operation ID and idempotency key.
//  5. Approval policy: P2.
//
// The Agent repeats checks 1 and 3 itself.
type Operator struct {
	hub    *Hub
	logger *slog.Logger
}

// NewOperator creates an Operator.
func NewOperator(hub *Hub, logger *slog.Logger) *Operator {
	return &Operator{hub: hub, logger: logger}
}

// opSpec is the policy and schema of one operation type.
type opSpec struct {
	action   iam.Action
	timeout  time.Duration
	validate func(json.RawMessage) error
}

var containerRefPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// specs lists the operation types the Control Plane may dispatch. An
// allowlisted type without an entry here cannot be sent: each one needs an
// explicit permission and payload schema.
var specs = map[protocol.OperationType]opSpec{
	protocol.OpDockerInfo: {
		action:   iam.ActionServerRuntimeView,
		timeout:  15 * time.Second,
		validate: emptyPayload,
	},
	protocol.OpDockerListContainers: {
		action:  iam.ActionServerRuntimeView,
		timeout: 15 * time.Second,
		validate: func(raw json.RawMessage) error {
			var req protocol.ListContainersRequest
			return strictDecode(raw, &req)
		},
	},
	protocol.OpDockerListNetworks: {
		action:   iam.ActionServerRuntimeView,
		timeout:  15 * time.Second,
		validate: emptyPayload,
	},
	protocol.OpContainerLogs: {
		action:  iam.ActionContainerLogsView,
		timeout: 30 * time.Second,
		validate: func(raw json.RawMessage) error {
			var req protocol.ContainerLogsRequest
			if err := strictDecode(raw, &req); err != nil {
				return err
			}
			if !containerRefPattern.MatchString(req.Container) {
				return errors.New("container must be a container ID or name")
			}
			if req.Tail < 1 || req.Tail > protocol.MaxLogLines {
				return fmt.Errorf("tail must be between 1 and %d", protocol.MaxLogLines)
			}
			return nil
		},
	},
}

// Run authorizes and dispatches an operation to serverID and returns its
// result. The caller must have checked that the server belongs to the
// principal's organization.
func (o *Operator) Run(ctx context.Context, role iam.Role, serverID uuid.UUID, opType protocol.OperationType, payload any) (json.RawMessage, error) {
	// 1. Allowlist.
	spec, ok := specs[opType]
	if !protocol.IsAllowed(opType) || !ok {
		return nil, httpx.NewError(http.StatusBadRequest, "OPERATION_NOT_ALLOWED", "This operation cannot be sent to an agent")
	}
	// 2. Policy.
	if err := iam.Check(role, spec.action); err != nil {
		return nil, err
	}
	// 3. Payload validation.
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if err := spec.validate(raw); err != nil {
		return nil, httpx.Invalid(map[string]string{"payload": err.Error()})
	}
	// 4. Idempotency.
	op := protocol.Operation{
		OperationID:    uuid.NewString(),
		ServerID:       serverID.String(),
		IdempotencyKey: uuid.NewString(),
		Type:           opType,
		TimeoutSeconds: int(spec.timeout / time.Second),
		Payload:        raw,
		CreatedAt:      time.Now().UTC(),
	}
	// 5. Approval policy: none of these operations requires approval (P2).

	// Wait a little longer than the Agent's own timeout for its report.
	ctx, cancel := context.WithTimeout(ctx, spec.timeout+5*time.Second)
	defer cancel()
	report, err := o.hub.execute(ctx, serverID, op)
	switch {
	case errors.Is(err, ErrNotConnected), errors.Is(err, errSessionClosed):
		return nil, httpx.NewError(http.StatusConflict, "AGENT_OFFLINE", "The agent of this server is not connected")
	case errors.Is(err, errTooManyOperations):
		return nil, httpx.NewError(http.StatusTooManyRequests, "AGENT_BUSY", "The agent is busy, try again in a moment")
	case errors.Is(err, context.DeadlineExceeded):
		return nil, httpx.NewError(http.StatusGatewayTimeout, "AGENT_TIMEOUT", "The agent did not answer in time")
	case err != nil:
		return nil, err
	}
	if report.Status == protocol.StatusSucceeded {
		return report.Result, nil
	}
	return nil, agentError(report)
}

// agentError converts a failed report into an API error. The Agent's message
// is shown to the user, bounded in length.
func agentError(report protocol.OperationStatusReport) error {
	code, message := protocol.ErrCodeExecution, "the operation failed"
	if report.Error != nil {
		code, message = report.Error.Code, report.Error.Message
	}
	if len(message) > 300 {
		message = message[:300]
	}
	switch code {
	case protocol.ErrCodeNotFound:
		return httpx.NewError(http.StatusNotFound, "CONTAINER_NOT_FOUND", "Container not found")
	case protocol.ErrCodeInvalidPayload:
		return httpx.Invalid(map[string]string{"payload": message})
	case protocol.ErrCodeNotSupported, protocol.ErrCodeNotAllowed:
		return httpx.NewError(http.StatusConflict, "AGENT_OUTDATED", "The agent does not support this operation; upgrade it")
	case protocol.ErrCodeUnavailable:
		return httpx.NewError(http.StatusServiceUnavailable, "DOCKER_UNAVAILABLE", "The agent cannot reach Docker on this server")
	case protocol.ErrCodeTimeout:
		return httpx.NewError(http.StatusGatewayTimeout, "AGENT_TIMEOUT", "The operation timed out on the server")
	}
	return httpx.NewError(http.StatusBadGateway, "AGENT_OPERATION_FAILED", message)
}

func emptyPayload(raw json.RawMessage) error {
	var v struct{}
	return strictDecode(raw, &v)
}

func strictDecode(raw json.RawMessage, v any) error {
	return protocol.Envelope{Type: "payload", Payload: raw}.Decode(v)
}
