package pki

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

// The API reaches the Certificate Signer over HTTP on a Unix socket that is
// shared only inside the Control Plane host (spec 3.2).
const signPath = "/v1/sign"

// SignRequest asks the signer for an Agent certificate. The API sends it only
// after it has validated a registration token or the Agent's current
// certificate.
type SignRequest struct {
	ServerID string `json:"server_id"`
	CSR      string `json:"csr_pem"`
	Reason   string `json:"reason"` // "register" or "renew", for the signer's log.
}

// SignResponse is the signed certificate.
type SignResponse struct {
	CertificatePEM string    `json:"certificate_pem"`
	Serial         string    `json:"serial"`
	NotAfter       time.Time `json:"not_after"`
}

type signerError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// Signer errors reported to the API.
var (
	ErrRateLimited = errors.New("pki: signer rate limit exceeded")
	ErrRejected    = errors.New("pki: signer rejected the request")
)

// SignerHandler serves the signing endpoint. It rate-limits issuance and logs
// every certificate it signs (spec 3.2), so a compromised API can obtain
// certificates only slowly and visibly.
func SignerHandler(ca *CA, ttl time.Duration, limiter *rate.Limiter, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+signPath, func(w http.ResponseWriter, r *http.Request) {
		var req SignRequest
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil {
			writeSignerError(w, http.StatusBadRequest, "INVALID_JSON", "invalid request body")
			return
		}
		serverID, err := uuid.Parse(req.ServerID)
		if err != nil || (req.Reason != "register" && req.Reason != "renew") {
			writeSignerError(w, http.StatusBadRequest, "INVALID_REQUEST", "server_id and reason are required")
			return
		}
		if !limiter.Allow() {
			logger.Warn("certificate request rate-limited", "server_id", serverID, "reason", req.Reason)
			writeSignerError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many certificate requests")
			return
		}
		issued, err := ca.SignAgentCSR(req.CSR, serverID, ttl)
		if errors.Is(err, ErrInvalidCSR) || errors.Is(err, ErrWeakKey) {
			writeSignerError(w, http.StatusUnprocessableEntity, "INVALID_CSR", err.Error())
			return
		}
		if err != nil {
			logger.Error("sign certificate", "server_id", serverID, "error", err)
			writeSignerError(w, http.StatusInternalServerError, "INTERNAL", "signing failed")
			return
		}
		logger.Info("certificate issued",
			"server_id", serverID,
			"serial", issued.Serial,
			"not_after", issued.NotAfter,
			"reason", req.Reason,
		)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(SignResponse{
			CertificatePEM: issued.CertificatePEM,
			Serial:         issued.Serial,
			NotAfter:       issued.NotAfter,
		})
	})
	return mux
}

func writeSignerError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(signerError{Code: code, Message: message})
}

// Client calls the Certificate Signer over its Unix socket.
type Client struct {
	http *http.Client
}

// NewClient creates a client for the signer listening on socketPath.
func NewClient(socketPath string) *Client {
	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", socketPath)
		},
		MaxIdleConns:    2,
		IdleConnTimeout: 30 * time.Second,
	}
	return &Client{http: &http.Client{Transport: transport, Timeout: 10 * time.Second}}
}

// Sign asks the signer to issue a certificate for serverID.
func (c *Client) Sign(ctx context.Context, req SignRequest) (SignResponse, error) {
	body, err := json.Marshal(req)
	if err != nil {
		return SignResponse{}, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://signer"+signPath, bytes.NewReader(body))
	if err != nil {
		return SignResponse{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(httpReq)
	if err != nil {
		return SignResponse{}, fmt.Errorf("pki: reach signer: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		var e signerError
		_ = json.NewDecoder(resp.Body).Decode(&e)
		switch resp.StatusCode {
		case http.StatusTooManyRequests:
			return SignResponse{}, ErrRateLimited
		case http.StatusUnprocessableEntity:
			return SignResponse{}, fmt.Errorf("%w: %s", ErrInvalidCSR, e.Message)
		}
		return SignResponse{}, fmt.Errorf("%w: %d %s", ErrRejected, resp.StatusCode, e.Code)
	}
	var out SignResponse
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return SignResponse{}, fmt.Errorf("pki: decode signer response: %w", err)
	}
	return out, nil
}
