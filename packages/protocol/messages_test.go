package protocol

import (
	"testing"
	"time"
)

func TestEnvelopeValidate(t *testing.T) {
	now := time.Now()
	env, err := NewEnvelope(TypeAgentHeartbeat, Heartbeat{DockerAvailable: true}, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := env.Validate(now); err != nil {
		t.Fatalf("fresh envelope rejected: %v", err)
	}

	old := env
	old.Timestamp = now.Add(-MaxClockSkew - time.Second)
	if old.Validate(now) == nil {
		t.Error("an envelope older than the allowed skew was accepted")
	}
	wrongVersion := env
	wrongVersion.ProtocolVersion = "2"
	if wrongVersion.Validate(now) == nil {
		t.Error("an unsupported protocol version was accepted")
	}
	noID := env
	noID.MessageID = ""
	if noID.Validate(now) == nil {
		t.Error("an envelope without message_id was accepted")
	}
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	env := Envelope{Type: TypeAgentHeartbeat, Payload: []byte(`{"docker_available":true,"shell":"rm -rf /"}`)}
	var hb Heartbeat
	if env.Decode(&hb) == nil {
		t.Error("a payload with an unknown field was accepted")
	}
}

func TestNewIDIsUUIDv4(t *testing.T) {
	id := NewID()
	if len(id) != 36 || id[14] != '4' {
		t.Errorf("NewID() = %q, want a UUIDv4", id)
	}
}
