package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"

	"github.com/your-org/unified-server/apps/api/internal/audit"
	"github.com/your-org/unified-server/apps/api/internal/pki"
	"github.com/your-org/unified-server/apps/api/internal/store"
	"github.com/your-org/unified-server/packages/protocol"
)

const (
	maxRequestBytes = 64 << 10
	signReasonReg   = "register"
	signReasonRenew = "renew"
)

// Signer issues Agent certificates. *pki.Client implements it.
type Signer interface {
	Sign(ctx context.Context, req pki.SignRequest) (pki.SignResponse, error)
}

// GatewayOptions configures the Agent Gateway.
type GatewayOptions struct {
	// OfflineAfter marks a server OFFLINE when its Agent has not sent a
	// heartbeat for this long (spec 7.7).
	OfflineAfter time.Duration
}

// Gateway serves the Agent endpoints (spec 6.16) on the dedicated mTLS
// listener. It validates client certificates, checks revocation on every
// request, and rate-limits registrations, connections, and messages.
type Gateway struct {
	db           *pgxpool.Pool
	queries      *store.Queries
	hub          *Hub
	signer       Signer
	logger       *slog.Logger
	offlineAfter time.Duration

	registerLimiter *keyedLimiter // per client IP
	agentLimiter    *keyedLimiter // per server: renewals and connection attempts
}

// NewGateway creates a Gateway.
func NewGateway(db *pgxpool.Pool, hub *Hub, signer Signer, logger *slog.Logger, opts GatewayOptions) *Gateway {
	return &Gateway{
		db:              db,
		queries:         store.New(db),
		hub:             hub,
		signer:          signer,
		logger:          logger,
		offlineAfter:    opts.OfflineAfter,
		registerLimiter: newKeyedLimiter(rate.Every(12*time.Second), 5),
		agentLimiter:    newKeyedLimiter(rate.Every(10*time.Second), 6),
	}
}

// TLSConfig returns the listener's TLS configuration. Client certificates are
// verified against the Agent CA when presented; every endpoint except
// register requires one (spec 6.16).
func TLSConfig(gatewayCert tls.Certificate, agentCA *x509.Certificate) *tls.Config {
	pool := x509.NewCertPool()
	pool.AddCert(agentCA)
	return &tls.Config{
		Certificates: []tls.Certificate{gatewayCert},
		ClientAuth:   tls.VerifyClientCertIfGiven,
		ClientCAs:    pool,
		MinVersion:   tls.VersionTLS13,
	}
}

// Handler returns the HTTP handler of the Agent Gateway.
func (g *Gateway) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+protocol.PathRegister, g.register)
	mux.HandleFunc("POST "+protocol.PathRenew, g.renew)
	mux.HandleFunc("GET "+protocol.PathConnect, g.connect)
	return requireProtocolVersion(mux)
}

func requireProtocolVersion(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if v := r.Header.Get(protocol.HeaderProtocolVersion); v != protocol.Version {
			writeGatewayError(w, http.StatusUpgradeRequired, "UNSUPPORTED_PROTOCOL_VERSION",
				fmt.Sprintf("this Control Plane speaks Agent protocol %s; upgrade the Agent", protocol.Version))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// register exchanges a one-time token and a CSR for a certificate. Consuming
// the token, signing, and storing the new certificate happen in one
// transaction: if signing fails, the token stays usable.
func (g *Gateway) register(w http.ResponseWriter, r *http.Request) {
	ip := remoteIP(r)
	if !g.registerLimiter.allow(ip) {
		writeGatewayError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many registration attempts")
		return
	}
	var req protocol.RegisterRequest
	if !decodeRequest(w, r, &req) {
		return
	}
	if !validTokenFormat(req.Token) {
		writeGatewayError(w, http.StatusUnauthorized, "INVALID_TOKEN", "the registration token is invalid, used, or expired")
		return
	}
	if _, err := pki.ParseCSR(req.CSR); err != nil {
		writeGatewayError(w, http.StatusUnprocessableEntity, "INVALID_CSR", err.Error())
		return
	}

	ctx := r.Context()
	tx, err := g.db.Begin(ctx)
	if err != nil {
		g.internalError(w, "begin transaction", err)
		return
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	q := g.queries.WithTx(tx)
	tok, err := q.ConsumeRegistrationToken(ctx, hashToken(req.Token))
	if errors.Is(err, pgx.ErrNoRows) {
		g.logger.Warn("agent registration rejected", "reason", "invalid token", "ip", ip)
		writeGatewayError(w, http.StatusUnauthorized, "INVALID_TOKEN", "the registration token is invalid, used, or expired")
		return
	}
	if err != nil {
		g.internalError(w, "consume token", err)
		return
	}

	signed, ok := g.sign(w, ctx, tok.ServerID, req.CSR, signReasonReg)
	if !ok {
		return
	}
	version := sanitize(req.AgentVersion, 50)
	agentID, err := q.UpsertAgent(ctx, store.UpsertAgentParams{
		ServerID:             tok.ServerID,
		Version:              optional(version),
		CertificateSerial:    &signed.Serial,
		CertificateExpiresAt: &signed.NotAfter,
	})
	if err != nil {
		g.internalError(w, "store agent", err)
		return
	}
	facts := cleanFacts(req.Host)
	if err := q.UpdateServerFacts(ctx, factsParams(tok.ServerID, facts, ip)); err != nil {
		g.internalError(w, "store host facts", err)
		return
	}
	if err := audit.Record(ctx, q, audit.Event{
		OrganizationID: tok.OrganizationID,
		Action:         audit.ActionAgentRegister,
		ResourceType:   audit.ResourceTypeAgent,
		ResourceID:     &agentID,
		Metadata: map[string]any{
			"server_id":          tok.ServerID,
			"token_created_by":   tok.CreatedBy,
			"certificate_serial": signed.Serial,
			"agent_version":      version,
			"hostname":           facts.Hostname,
			"machine_id":         facts.MachineID,
		},
		IPAddress: ip,
	}); err != nil {
		g.internalError(w, "audit", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		g.internalError(w, "commit", err)
		return
	}

	// A previous registration of this server is superseded.
	g.hub.Disconnect(tok.ServerID)
	g.logger.Info("agent registered", "server_id", tok.ServerID, "agent_id", agentID, "serial", signed.Serial, "ip", ip)
	writeJSON(w, http.StatusOK, protocol.CertificateResponse{
		ServerID:    tok.ServerID.String(),
		AgentID:     agentID.String(),
		Certificate: signed.CertificatePEM,
		ExpiresAt:   signed.NotAfter,
	})
}

// renew issues a new certificate to an Agent that presents its current one.
func (g *Gateway) renew(w http.ResponseWriter, r *http.Request) {
	ident, ok := g.authenticate(w, r)
	if !ok {
		return
	}
	if !g.agentLimiter.allow(ident.serverID.String()) {
		writeGatewayError(w, http.StatusTooManyRequests, "RATE_LIMITED", "too many requests")
		return
	}
	var req protocol.RenewRequest
	if !decodeRequest(w, r, &req) {
		return
	}
	if _, err := pki.ParseCSR(req.CSR); err != nil {
		writeGatewayError(w, http.StatusUnprocessableEntity, "INVALID_CSR", err.Error())
		return
	}

	ctx := r.Context()
	signed, ok := g.sign(w, ctx, ident.serverID, req.CSR, signReasonRenew)
	if !ok {
		return
	}

	tx, err := g.db.Begin(ctx)
	if err != nil {
		g.internalError(w, "begin transaction", err)
		return
	}
	defer tx.Rollback(ctx) // No-op after Commit.

	q := g.queries.WithTx(tx)
	n, err := q.RenewAgentCertificate(ctx, store.RenewAgentCertificateParams{
		NewSerial:            &signed.Serial,
		CertificateExpiresAt: &signed.NotAfter,
		ServerID:             ident.serverID,
		CurrentSerial:        &ident.serial,
	})
	if err != nil {
		g.internalError(w, "renew certificate", err)
		return
	}
	if n == 0 {
		// Revoked or renewed concurrently since authenticate.
		writeGatewayError(w, http.StatusConflict, "CERTIFICATE_SUPERSEDED", "the certificate is no longer current")
		return
	}
	if err := audit.Record(ctx, q, audit.Event{
		OrganizationID: ident.organizationID,
		Action:         audit.ActionAgentRenew,
		ResourceType:   audit.ResourceTypeAgent,
		ResourceID:     &ident.agentID,
		Metadata: map[string]any{
			"server_id":       ident.serverID,
			"previous_serial": ident.serial,
			"serial":          signed.Serial,
			"expires_at":      signed.NotAfter,
		},
		IPAddress: remoteIP(r),
	}); err != nil {
		g.internalError(w, "audit", err)
		return
	}
	if err := tx.Commit(ctx); err != nil {
		g.internalError(w, "commit", err)
		return
	}

	g.logger.Info("agent certificate renewed", "server_id", ident.serverID, "serial", signed.Serial, "expires_at", signed.NotAfter)
	writeJSON(w, http.StatusOK, protocol.CertificateResponse{
		ServerID:    ident.serverID.String(),
		AgentID:     ident.agentID.String(),
		Certificate: signed.CertificatePEM,
		ExpiresAt:   signed.NotAfter,
	})
}

func (g *Gateway) sign(w http.ResponseWriter, ctx context.Context, serverID uuid.UUID, csr, reason string) (pki.SignResponse, bool) {
	signed, err := g.signer.Sign(ctx, pki.SignRequest{ServerID: serverID.String(), CSR: csr, Reason: reason})
	switch {
	case errors.Is(err, pki.ErrRateLimited):
		writeGatewayError(w, http.StatusTooManyRequests, "RATE_LIMITED", "certificate issuance is rate-limited, retry later")
		return pki.SignResponse{}, false
	case errors.Is(err, pki.ErrInvalidCSR):
		writeGatewayError(w, http.StatusUnprocessableEntity, "INVALID_CSR", err.Error())
		return pki.SignResponse{}, false
	case err != nil:
		g.logger.Error("certificate signer unavailable", "server_id", serverID, "error", err)
		writeGatewayError(w, http.StatusServiceUnavailable, "SIGNER_UNAVAILABLE", "the certificate signer is unavailable, retry later")
		return pki.SignResponse{}, false
	}
	return signed, true
}

// identity is an authenticated Agent.
type identity struct {
	serverID       uuid.UUID
	agentID        uuid.UUID
	organizationID uuid.UUID
	serial         string
	notAfter       time.Time
}

// authenticate checks the client certificate: it must chain to the Agent CA
// (checked by TLS), name a server, and be that server's current, unrevoked
// certificate (spec 7.2: revocation is checked on every connection, without
// CRLs).
func (g *Gateway) authenticate(w http.ResponseWriter, r *http.Request) (identity, bool) {
	if r.TLS == nil || len(r.TLS.VerifiedChains) == 0 || len(r.TLS.VerifiedChains[0]) == 0 {
		writeGatewayError(w, http.StatusUnauthorized, "CLIENT_CERTIFICATE_REQUIRED", "a valid Agent client certificate is required")
		return identity{}, false
	}
	cert := r.TLS.VerifiedChains[0][0]
	serverID, err := pki.ServerIDFromCertificate(cert)
	if err != nil {
		writeGatewayError(w, http.StatusUnauthorized, "INVALID_CLIENT_CERTIFICATE", "the client certificate does not identify a server")
		return identity{}, false
	}
	row, err := g.queries.GetAgentForConnection(r.Context(), serverID)
	if errors.Is(err, pgx.ErrNoRows) {
		g.logger.Warn("agent rejected", "reason", "unknown server", "server_id", serverID, "ip", remoteIP(r))
		writeGatewayError(w, http.StatusUnauthorized, "AGENT_UNKNOWN", "this Agent is not registered")
		return identity{}, false
	}
	if err != nil {
		g.internalError(w, "load agent", err)
		return identity{}, false
	}
	serial := pki.SerialString(cert.SerialNumber)
	if row.RevokedAt != nil {
		g.logger.Warn("agent rejected", "reason", "revoked", "server_id", serverID, "ip", remoteIP(r))
		writeGatewayError(w, http.StatusForbidden, "AGENT_REVOKED", "this Agent has been revoked")
		return identity{}, false
	}
	if row.CertificateSerial == nil || *row.CertificateSerial != serial {
		g.logger.Warn("agent rejected", "reason", "certificate superseded", "server_id", serverID, "ip", remoteIP(r))
		writeGatewayError(w, http.StatusUnauthorized, "CERTIFICATE_SUPERSEDED", "this certificate has been replaced")
		return identity{}, false
	}
	return identity{
		serverID:       serverID,
		agentID:        row.ID,
		organizationID: row.OrganizationID,
		serial:         serial,
		notAfter:       cert.NotAfter,
	}, true
}

// RunOfflineSweeper marks servers OFFLINE when their Agent missed its
// heartbeats, and closes such stale connections. It returns when ctx ends.
func (g *Gateway) RunOfflineSweeper(ctx context.Context) {
	interval := max(g.offlineAfter/3, time.Second)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		before := time.Now().Add(-g.offlineAfter)
		ids, err := g.queries.MarkStaleServersOffline(ctx, &before)
		if err != nil {
			if ctx.Err() == nil {
				g.logger.Error("mark stale servers offline", "error", err)
			}
			continue
		}
		for _, id := range ids {
			g.logger.Warn("agent missed heartbeats, server marked offline", "server_id", id)
			g.hub.Disconnect(id)
		}
	}
}

func (g *Gateway) internalError(w http.ResponseWriter, what string, err error) {
	g.logger.Error("agent gateway: "+what, "error", err)
	writeGatewayError(w, http.StatusInternalServerError, "INTERNAL", "internal error")
}

func decodeRequest(w http.ResponseWriter, r *http.Request, v any) bool {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRequestBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		writeGatewayError(w, http.StatusBadRequest, "INVALID_JSON", "request body must be a JSON object with known fields")
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeGatewayError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, protocol.GatewayError{Code: code, Message: message})
}

// remoteIP is the address the Agent connects from. Behind the TLS
// passthrough proxy (spec 7.1) it is the proxy's address unless the proxy
// forwards the client address with the PROXY protocol.
func remoteIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return ""
	}
	return host
}

// cleanFacts bounds the host facts to the column sizes and strips control
// characters: they come from the VPS and are shown in the dashboard.
func cleanFacts(f protocol.HostFacts) protocol.HostFacts {
	return protocol.HostFacts{
		Hostname:      sanitize(f.Hostname, 255),
		MachineID:     sanitize(f.MachineID, 64),
		OSName:        sanitize(f.OSName, 100),
		Architecture:  sanitize(f.Architecture, 50),
		DockerVersion: sanitize(f.DockerVersion, 50),
	}
}

func factsParams(serverID uuid.UUID, f protocol.HostFacts, ip string) store.UpdateServerFactsParams {
	return store.UpdateServerFactsParams{
		ID:            serverID,
		Hostname:      optional(f.Hostname),
		IpAddress:     optional(ip),
		OsName:        optional(f.OSName),
		Architecture:  optional(f.Architecture),
		DockerVersion: optional(f.DockerVersion),
		MachineID:     optional(f.MachineID),
	}
}

func sanitize(s string, maxRunes int) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if runes := []rune(s); len(runes) > maxRunes {
		s = string(runes[:maxRunes])
	}
	return s
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
