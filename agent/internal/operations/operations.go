// Package operations enforces the operation allowlist, lifecycle,
// idempotency, and timeouts on the Agent (spec 7.4–7.6, 12.11). The Agent
// repeats the Control Plane's allowlist and payload checks on its own, so a
// compromised Control Plane cannot make it run anything else.
package operations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/your-org/unified-server/packages/protocol"
)

const (
	defaultTimeout = time.Minute
	maxTimeout     = time.Hour
	// recentLimit bounds the number of remembered operation IDs.
	recentLimit = 1000
)

// Handler executes one operation type. It returns the result to report, or
// an error. Return a *protocol.OperationError to choose the error code.
type Handler func(ctx context.Context, payload json.RawMessage) (any, error)

// Dispatcher runs operations sent by the Control Plane.
type Dispatcher struct {
	serverID string
	handlers map[protocol.OperationType]Handler

	mu     sync.Mutex
	recent map[string]protocol.OperationStatusReport
	order  []string
}

// NewDispatcher creates a Dispatcher for this Agent's server. Handlers may
// only be registered for allowlisted operation types.
func NewDispatcher(serverID string, handlers map[protocol.OperationType]Handler) *Dispatcher {
	for t := range handlers {
		if !protocol.IsAllowed(t) {
			panic("operations: handler for an operation type that is not on the allowlist: " + string(t))
		}
	}
	return &Dispatcher{serverID: serverID, handlers: handlers, recent: make(map[string]protocol.OperationStatusReport)}
}

// Execute validates and runs op, and returns its final status. An operation
// ID that was already executed returns the earlier result without running
// again (spec 7.6).
//
// Recent IDs are kept in memory only; persisting them across restarts is
// required before destructive operations are implemented.
func (d *Dispatcher) Execute(ctx context.Context, op protocol.Operation) protocol.OperationStatusReport {
	if op.OperationID == "" {
		return failed(op, protocol.ErrCodeInvalidPayload, "operation_id is required")
	}
	d.mu.Lock()
	if report, ok := d.recent[op.OperationID]; ok {
		d.mu.Unlock()
		return report
	}
	d.mu.Unlock()

	report := d.run(ctx, op)
	// Read-only results can be large (logs) and re-running them is harmless,
	// so only state-changing operations are remembered.
	if !protocol.IsReadOnly(op.Type) {
		d.remember(report)
	}
	return report
}

func (d *Dispatcher) run(ctx context.Context, op protocol.Operation) protocol.OperationStatusReport {
	if !protocol.IsAllowed(op.Type) {
		return failed(op, protocol.ErrCodeNotAllowed, "operation type is not on the Agent's allowlist")
	}
	if op.ServerID != d.serverID {
		return failed(op, protocol.ErrCodeInvalidPayload, "operation is addressed to another server")
	}
	handler, ok := d.handlers[op.Type]
	if !ok {
		return failed(op, protocol.ErrCodeNotSupported, "this Agent version does not support the operation")
	}

	timeout := defaultTimeout
	if op.TimeoutSeconds > 0 {
		timeout = min(time.Duration(op.TimeoutSeconds)*time.Second, maxTimeout)
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	result, err := handler(ctx, op.Payload)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return failed(op, protocol.ErrCodeTimeout, "operation timed out")
	}
	if err != nil {
		var opErr *protocol.OperationError
		if errors.As(err, &opErr) {
			return failed(op, opErr.Code, opErr.Message)
		}
		return failed(op, protocol.ErrCodeExecution, err.Error())
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return failed(op, protocol.ErrCodeExecution, "cannot encode the result")
	}
	return protocol.OperationStatusReport{OperationID: op.OperationID, Status: protocol.StatusSucceeded, Result: raw}
}

func (d *Dispatcher) remember(report protocol.OperationStatusReport) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if _, ok := d.recent[report.OperationID]; ok {
		return
	}
	d.recent[report.OperationID] = report
	d.order = append(d.order, report.OperationID)
	if len(d.order) > recentLimit {
		delete(d.recent, d.order[0])
		d.order = d.order[1:]
	}
}

func failed(op protocol.Operation, code, message string) protocol.OperationStatusReport {
	return protocol.OperationStatusReport{
		OperationID: op.OperationID,
		Status:      protocol.StatusFailed,
		Error:       &protocol.OperationError{Code: code, Message: message},
	}
}

// Decode strictly decodes an operation payload into v: unknown fields are
// rejected, so a payload never carries options the handler ignores.
func Decode(payload json.RawMessage, v any) error {
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return &protocol.OperationError{Code: protocol.ErrCodeInvalidPayload, Message: "invalid payload: " + err.Error()}
	}
	return nil
}
