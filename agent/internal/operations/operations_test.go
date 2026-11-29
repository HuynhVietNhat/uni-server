package operations

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/your-org/unified-server/packages/protocol"
)

const serverID = "11111111-1111-4111-8111-111111111111"

func newOp(id string, t protocol.OperationType) protocol.Operation {
	return protocol.Operation{OperationID: id, ServerID: serverID, Type: t, Payload: json.RawMessage(`{}`)}
}

func TestRejectsOperationsNotOnTheAllowlist(t *testing.T) {
	d := NewDispatcher(serverID, nil)
	report := d.Execute(context.Background(), newOp("op-1", "shell.exec"))
	if report.Status != protocol.StatusFailed || report.Error.Code != protocol.ErrCodeNotAllowed {
		t.Errorf("report = %+v, want FAILED %s", report, protocol.ErrCodeNotAllowed)
	}
}

func TestAllowlistedButUnimplementedIsNotSupported(t *testing.T) {
	d := NewDispatcher(serverID, nil)
	report := d.Execute(context.Background(), newOp("op-1", protocol.OpComposeDeploy))
	if report.Error == nil || report.Error.Code != protocol.ErrCodeNotSupported {
		t.Errorf("report = %+v, want %s", report, protocol.ErrCodeNotSupported)
	}
}

func TestRejectsOperationsForAnotherServer(t *testing.T) {
	d := NewDispatcher(serverID, map[protocol.OperationType]Handler{
		protocol.OpServerInfo: func(context.Context, json.RawMessage) (any, error) { return "ok", nil },
	})
	op := newOp("op-1", protocol.OpServerInfo)
	op.ServerID = "22222222-2222-4222-8222-222222222222"
	if report := d.Execute(context.Background(), op); report.Status != protocol.StatusFailed {
		t.Errorf("an operation for another server ran: %+v", report)
	}
}

func TestDuplicateOperationRunsOnce(t *testing.T) {
	runs := 0
	d := NewDispatcher(serverID, map[protocol.OperationType]Handler{
		protocol.OpContainerRestart: func(context.Context, json.RawMessage) (any, error) { runs++; return runs, nil },
	})
	first := d.Execute(context.Background(), newOp("op-1", protocol.OpContainerRestart))
	second := d.Execute(context.Background(), newOp("op-1", protocol.OpContainerRestart))
	if runs != 1 || string(first.Result) != string(second.Result) {
		t.Errorf("runs = %d, results %s / %s; want one run and the same result", runs, first.Result, second.Result)
	}
}

func TestHandlerForUnlistedTypePanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("registering a handler outside the allowlist did not panic")
		}
	}()
	NewDispatcher(serverID, map[protocol.OperationType]Handler{"shell.exec": nil})
}

func TestReadOnlyResultsAreNotRemembered(t *testing.T) {
	runs := 0
	d := NewDispatcher(serverID, map[protocol.OperationType]Handler{
		protocol.OpContainerLogs: func(context.Context, json.RawMessage) (any, error) { runs++; return runs, nil },
	})
	d.Execute(context.Background(), newOp("op-1", protocol.OpContainerLogs))
	d.Execute(context.Background(), newOp("op-1", protocol.OpContainerLogs))
	if runs != 2 || len(d.recent) != 0 {
		t.Errorf("runs = %d, remembered = %d; want a read-only operation re-run and not stored", runs, len(d.recent))
	}
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	var req protocol.ContainerLogsRequest
	if err := Decode(json.RawMessage(`{"container":"web","tail":10,"privileged":true}`), &req); err == nil {
		t.Error("a payload with an unknown field was accepted")
	}
}
