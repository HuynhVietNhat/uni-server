package protocol

import (
	"encoding/json"
	"time"
)

// Version is the current Agent protocol version, negotiated when an Agent
// connects (spec 7.3).
const Version = "1"

// Envelope wraps every message exchanged between the Control Plane and an
// Agent (spec 7.3).
type Envelope struct {
	ProtocolVersion string          `json:"protocol_version"`
	MessageID       string          `json:"message_id"`
	Type            string          `json:"type"`
	Timestamp       time.Time       `json:"timestamp"`
	CorrelationID   string          `json:"correlation_id,omitempty"`
	Payload         json.RawMessage `json:"payload"`
}
