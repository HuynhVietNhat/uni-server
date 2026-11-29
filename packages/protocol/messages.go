package protocol

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Message types carried in Envelope.Type on the Agent WebSocket.
const (
	// TypeAgentHello is the first message of every connection, sent by the Agent.
	TypeAgentHello = "agent.hello"
	// TypeGatewayWelcome answers the hello and starts the session.
	TypeGatewayWelcome = "gateway.welcome"
	// TypeAgentHeartbeat is sent by the Agent every HeartbeatInterval (spec 7.7).
	TypeAgentHeartbeat = "agent.heartbeat"
	// TypeOperationExecute asks the Agent to run an operation (spec 7.4).
	TypeOperationExecute = "operation.execute"
	// TypeOperationStatus reports an operation's lifecycle state (spec 7.5).
	TypeOperationStatus = "operation.status"
)

// HeartbeatInterval is how often the Agent sends a heartbeat (spec 7.7).
const HeartbeatInterval = 30 * time.Second

// MaxClockSkew bounds how far an envelope timestamp may differ from the
// receiver's clock. Older or future messages are rejected (spec 12.1: replay
// protection through timestamp validation).
const MaxClockSkew = 5 * time.Minute

// MaxMessageBytes bounds the size of one WebSocket message.
const MaxMessageBytes = 1 << 20

// AgentHello opens a session.
type AgentHello struct {
	AgentVersion string    `json:"agent_version"`
	Host         HostFacts `json:"host"`
}

// GatewayWelcome accepts a session.
type GatewayWelcome struct {
	ServerID                 string `json:"server_id"`
	HeartbeatIntervalSeconds int    `json:"heartbeat_interval_seconds"`
}

// Heartbeat reports that the Agent is alive and whether Docker is reachable.
type Heartbeat struct {
	DockerAvailable bool   `json:"docker_available"`
	DockerVersion   string `json:"docker_version,omitempty"`
}

// OperationError explains why an operation failed.
type OperationError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Operation error codes reported by the Agent.
const (
	ErrCodeNotAllowed     = "OPERATION_NOT_ALLOWED"   // Not on the Agent's allowlist.
	ErrCodeNotSupported   = "OPERATION_NOT_SUPPORTED" // On the allowlist, not implemented by this Agent version.
	ErrCodeInvalidPayload = "INVALID_PAYLOAD"
	ErrCodeExecution      = "EXECUTION_FAILED"
	ErrCodeNotFound       = "NOT_FOUND" // For example an unknown container.
	ErrCodeUnavailable    = "DOCKER_UNAVAILABLE"
	ErrCodeTimeout        = "TIMEOUT"
)

// OperationStatusReport is the payload of TypeOperationStatus.
type OperationStatusReport struct {
	OperationID string          `json:"operation_id"`
	Status      OperationStatus `json:"status"`
	Error       *OperationError `json:"error,omitempty"`
	Result      json.RawMessage `json:"result,omitempty"`
}

// NewEnvelope wraps payload in an envelope with a new message ID.
func NewEnvelope(msgType string, payload any, correlationID string) (Envelope, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Envelope{}, fmt.Errorf("protocol: encode %s: %w", msgType, err)
	}
	return Envelope{
		ProtocolVersion: Version,
		MessageID:       NewID(),
		Type:            msgType,
		Timestamp:       time.Now().UTC(),
		CorrelationID:   correlationID,
		Payload:         raw,
	}, nil
}

// Validate checks the protocol version, message ID, and timestamp.
func (e Envelope) Validate(now time.Time) error {
	switch {
	case e.ProtocolVersion != Version:
		return fmt.Errorf("protocol: unsupported version %q", e.ProtocolVersion)
	case e.MessageID == "" || len(e.MessageID) > 64:
		return errors.New("protocol: invalid message_id")
	case e.Type == "":
		return errors.New("protocol: missing type")
	case e.Timestamp.Before(now.Add(-MaxClockSkew)) || e.Timestamp.After(now.Add(MaxClockSkew)):
		return errors.New("protocol: timestamp outside the allowed clock skew")
	}
	return nil
}

// Decode unmarshals the payload into v, rejecting unknown fields.
func (e Envelope) Decode(v any) error {
	if err := strictUnmarshal(e.Payload, v); err != nil {
		return fmt.Errorf("protocol: decode %s payload: %w", e.Type, err)
	}
	return nil
}

// NewID returns a random UUIDv4 string. The protocol package has no
// dependencies, so it does not use a UUID library.
func NewID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Error makes OperationError usable as an error, so that Agent handlers can
// return one to choose the reported code.
func (e *OperationError) Error() string {
	return e.Code + ": " + e.Message
}
