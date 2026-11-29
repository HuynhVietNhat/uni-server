package protocol

import "time"

// Agent Gateway paths (spec 6.16).
const (
	PathRegister = "/agent/v1/register"
	PathRenew    = "/agent/v1/renew"
	PathConnect  = "/agent/v1/connect"
)

// HeaderProtocolVersion carries the Agent's protocol version on every request
// to the Agent Gateway. The gateway rejects versions it does not support
// (spec 7.3: the protocol version is negotiated during connection).
const HeaderProtocolVersion = "Unified-Protocol-Version"

// ServerURNPrefix prefixes the server ID in Agent certificate subjects
// (spec 7.2): urn:unified-server:server:<server-id>.
const ServerURNPrefix = "urn:unified-server:server:"

// HostFacts describes the VPS. The Agent reports them when it registers and
// each time it connects (spec 7.2).
type HostFacts struct {
	Hostname      string `json:"hostname"`
	MachineID     string `json:"machine_id"`
	OSName        string `json:"os_name"`
	Architecture  string `json:"architecture"`
	DockerVersion string `json:"docker_version,omitempty"`
}

// RegisterRequest exchanges a one-time registration token and a CSR for a
// client certificate. The Agent generates its private key locally; only the
// CSR leaves the VPS.
type RegisterRequest struct {
	Token        string    `json:"token"`
	CSR          string    `json:"csr_pem"`
	AgentVersion string    `json:"agent_version"`
	Host         HostFacts `json:"host"`
}

// RenewRequest renews the certificate. The request is authenticated with the
// current certificate (mTLS); the CSR carries a new key.
type RenewRequest struct {
	CSR string `json:"csr_pem"`
}

// CertificateResponse answers registration and renewal.
type CertificateResponse struct {
	ServerID    string    `json:"server_id"`
	AgentID     string    `json:"agent_id"`
	Certificate string    `json:"certificate_pem"`
	ExpiresAt   time.Time `json:"expires_at"`
}

// GatewayError is the error body of the Agent Gateway.
type GatewayError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}
