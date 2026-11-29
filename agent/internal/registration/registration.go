// Package registration registers the Agent with a one-time token and CSR,
// and renews its certificate (spec 7.2).
package registration

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/your-org/unified-server/agent/internal/config"
	"github.com/your-org/unified-server/agent/internal/security"
	"github.com/your-org/unified-server/packages/protocol"
)

// GatewayError is an error response from the Agent Gateway.
type GatewayError struct {
	Status  int
	Code    string
	Message string
}

func (e *GatewayError) Error() string {
	return fmt.Sprintf("gateway: %d %s: %s", e.Status, e.Code, e.Message)
}

// Permanent reports whether retrying cannot succeed without an operator,
// for example a used token or a revoked Agent.
func (e *GatewayError) Permanent() bool {
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusUpgradeRequired, http.StatusUnprocessableEntity:
		return true
	}
	return false
}

// HTTPClient returns a client that pins the gateway certificate and
// presents client, if it is not nil.
func HTTPClient(cfg config.Config, client *tls.Certificate) (*http.Client, error) {
	tlsCfg, err := security.PinnedTLSConfig(cfg.GatewayFingerprint, client)
	if err != nil {
		return nil, err
	}
	return &http.Client{
		Transport: &http.Transport{TLSClientConfig: tlsCfg, ForceAttemptHTTP2: false, TLSHandshakeTimeout: 10 * time.Second},
		Timeout:   30 * time.Second,
	}, nil
}

// Register exchanges token for a certificate and stores the new key and
// certificate in the state directory.
func Register(ctx context.Context, cfg config.Config, store *security.Store, token, agentVersion string, host protocol.HostFacts) (protocol.CertificateResponse, error) {
	keyPEM, csrPEM, err := security.NewKeyAndCSR()
	if err != nil {
		return protocol.CertificateResponse{}, err
	}
	client, err := HTTPClient(cfg, nil)
	if err != nil {
		return protocol.CertificateResponse{}, err
	}
	var resp protocol.CertificateResponse
	if err := post(ctx, client, cfg.ControlPlaneURL+protocol.PathRegister, protocol.RegisterRequest{
		Token:        token,
		CSR:          csrPEM,
		AgentVersion: agentVersion,
		Host:         host,
	}, &resp); err != nil {
		return protocol.CertificateResponse{}, err
	}
	if err := store.Save(keyPEM, resp.Certificate); err != nil {
		return protocol.CertificateResponse{}, err
	}
	return resp, nil
}

// Renew obtains a certificate for a new key, authenticating with the
// current certificate, and stores it.
func Renew(ctx context.Context, cfg config.Config, store *security.Store, current tls.Certificate) (protocol.CertificateResponse, error) {
	keyPEM, csrPEM, err := security.NewKeyAndCSR()
	if err != nil {
		return protocol.CertificateResponse{}, err
	}
	client, err := HTTPClient(cfg, &current)
	if err != nil {
		return protocol.CertificateResponse{}, err
	}
	var resp protocol.CertificateResponse
	if err := post(ctx, client, cfg.ControlPlaneURL+protocol.PathRenew, protocol.RenewRequest{CSR: csrPEM}, &resp); err != nil {
		return protocol.CertificateResponse{}, err
	}
	if err := store.Save(keyPEM, resp.Certificate); err != nil {
		return protocol.CertificateResponse{}, err
	}
	return resp, nil
}

func post(ctx context.Context, client *http.Client, url string, body, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(protocol.HeaderProtocolVersion, protocol.Version)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return decodeGatewayError(resp)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

func decodeGatewayError(resp *http.Response) error {
	var body protocol.GatewayError
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if body.Code == "" {
		body.Code = "HTTP_" + fmt.Sprint(resp.StatusCode)
		body.Message = resp.Status
	}
	return &GatewayError{Status: resp.StatusCode, Code: body.Code, Message: body.Message}
}

// AsGatewayError returns the GatewayError in err's chain, if any.
func AsGatewayError(err error) (*GatewayError, bool) {
	var gwErr *GatewayError
	ok := errors.As(err, &gwErr)
	return gwErr, ok
}

// ErrorFromResponse converts a non-101 WebSocket handshake response.
func ErrorFromResponse(resp *http.Response) error {
	return decodeGatewayError(resp)
}
