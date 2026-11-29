// Package audit records append-only audit events (spec 12.8).
package audit

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/google/uuid"

	"github.com/your-org/unified-server/apps/api/internal/store"
)

// Actions recorded in audit_events.action.
const (
	ActionServerCreate     = "server.create"
	ActionServerUpdate     = "server.update"
	ActionServerDelete     = "server.delete"
	ActionAgentInstall     = "agent.install_token.create"
	ActionAgentRegister    = "agent.register"
	ActionAgentRenew       = "agent.certificate.renew"
	ActionAgentRevoke      = "agent.revoke"
	ResourceTypeServer     = "SERVER"
	ResourceTypeAgent      = "AGENT"
	metadataSecretRedacted = "[redacted]"
)

// Event is one audit record. ActorID is nil for actions without a user, such
// as an Agent registering itself with a token.
type Event struct {
	OrganizationID uuid.UUID
	ActorID        *uuid.UUID
	Action         string
	ResourceType   string
	ResourceID     *uuid.UUID
	Metadata       map[string]any
	IPAddress      string
}

// Record inserts e. Pass queries bound to the transaction that performs the
// audited change, so that the change and its record commit together.
//
// Metadata must never contain secrets; keys named "token", "password", or
// "secret" are redacted as a safeguard.
func Record(ctx context.Context, q *store.Queries, e Event) error {
	metadata := map[string]any{}
	for k, v := range e.Metadata {
		switch k {
		case "token", "password", "secret":
			v = metadataSecretRedacted
		}
		metadata[k] = v
	}
	raw, err := json.Marshal(metadata)
	if err != nil {
		return fmt.Errorf("audit: encode metadata: %w", err)
	}
	return q.InsertAuditEvent(ctx, store.InsertAuditEventParams{
		OrganizationID: e.OrganizationID,
		ActorID:        e.ActorID,
		Action:         e.Action,
		ResourceType:   e.ResourceType,
		ResourceID:     e.ResourceID,
		Metadata:       raw,
		IpAddress:      e.IPAddress,
	})
}
