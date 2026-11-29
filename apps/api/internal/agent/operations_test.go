package agent

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"testing"

	"github.com/google/uuid"

	"github.com/your-org/unified-server/apps/api/internal/iam"
	"github.com/your-org/unified-server/apps/api/internal/platform/httpx"
	"github.com/your-org/unified-server/packages/protocol"
)

func apiErrorCode(t *testing.T, err error) (int, string) {
	t.Helper()
	var apiErr *httpx.Error
	if !errors.As(err, &apiErr) {
		t.Fatalf("err = %v, want an API error", err)
	}
	return apiErr.Status, apiErr.Code
}

func TestOperatorChecksBeforeDispatch(t *testing.T) {
	op := NewOperator(NewHub(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	ctx := context.Background()
	server := uuid.New()

	cases := []struct {
		name     string
		role     iam.Role
		opType   protocol.OperationType
		payload  any
		wantCode string
	}{
		{"not in the protocol", iam.RoleOwner, "shell.exec", struct{}{}, "OPERATION_NOT_ALLOWED"},
		{"allowlisted but no Control Plane policy", iam.RoleOwner, protocol.OpContainerRunOneOff, struct{}{}, "OPERATION_NOT_ALLOWED"},
		{"viewer reads logs", iam.RoleViewer, protocol.OpContainerLogs, protocol.ContainerLogsRequest{Container: "web", Tail: 10}, "FORBIDDEN"},
		{"path in container name", iam.RoleOwner, protocol.OpContainerLogs, protocol.ContainerLogsRequest{Container: "../x", Tail: 10}, "VALIDATION_FAILED"},
		{"tail too large", iam.RoleOwner, protocol.OpContainerLogs, protocol.ContainerLogsRequest{Container: "web", Tail: protocol.MaxLogLines + 1}, "VALIDATION_FAILED"},
		{"unknown payload field", iam.RoleOwner, protocol.OpDockerInfo, map[string]any{"privileged": true}, "VALIDATION_FAILED"},
		{"valid but agent offline", iam.RoleViewer, protocol.OpDockerListContainers, protocol.ListContainersRequest{All: true}, "AGENT_OFFLINE"},
	}
	for _, tc := range cases {
		_, err := op.Run(ctx, tc.role, server, tc.opType, tc.payload)
		if _, code := apiErrorCode(t, err); code != tc.wantCode {
			t.Errorf("%s: code = %s, want %s", tc.name, code, tc.wantCode)
		}
	}
}

func TestAgentErrorMapping(t *testing.T) {
	for code, want := range map[string]int{
		protocol.ErrCodeNotFound:     http.StatusNotFound,
		protocol.ErrCodeNotSupported: http.StatusConflict,
		protocol.ErrCodeUnavailable:  http.StatusServiceUnavailable,
		protocol.ErrCodeExecution:    http.StatusBadGateway,
	} {
		err := agentError(protocol.OperationStatusReport{Status: protocol.StatusFailed, Error: &protocol.OperationError{Code: code, Message: "m"}})
		if status, _ := apiErrorCode(t, err); status != want {
			t.Errorf("%s: status = %d, want %d", code, status, want)
		}
	}
}

func TestSessionDeliverOnlyToWaitingCaller(t *testing.T) {
	s := &session{done: make(chan struct{}), pending: map[string]chan protocol.OperationStatusReport{}}
	ch := make(chan protocol.OperationStatusReport, 1)
	s.pending["op-1"] = ch
	if s.deliver(protocol.OperationStatusReport{OperationID: "op-2", Status: protocol.StatusSucceeded}) {
		t.Error("a status for an unknown operation was delivered")
	}
	if !s.deliver(protocol.OperationStatusReport{OperationID: "op-1", Status: protocol.StatusSucceeded}) {
		t.Fatal("the status was not delivered")
	}
	// A duplicate must not block the session's read loop.
	s.deliver(protocol.OperationStatusReport{OperationID: "op-1", Status: protocol.StatusFailed})
	if got := <-ch; got.Status != protocol.StatusSucceeded {
		t.Errorf("first status = %s, want SUCCEEDED", got.Status)
	}
}
