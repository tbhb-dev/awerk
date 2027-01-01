// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerkserver assembles workers' persistence and authenticated HTTP APIs.
package awerkserver

import (
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	protocol "go.tbhb.dev/awerk/internal/httpapi/worker"
	management "go.tbhb.dev/awerk/internal/httpapi/workers"
	"go.tbhb.dev/awerk/internal/modules/identity"
	"go.tbhb.dev/awerk/internal/modules/secrets"
	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/modules/workers/internal/app"
	"go.tbhb.dev/awerk/internal/modules/workers/internal/store"
	"go.tbhb.dev/awerk/internal/platform/database"
	"go.tbhb.dev/awerk/internal/platform/httpserver"
	"go.tbhb.dev/awerk/internal/platform/spiffe"
)

// Authority is the server's started identity issuer.
type Authority interface {
	protocol.Authority
	management.Authority
	Bundle() (identity.Bundle, error)
	ServerCertificate(context.Context) (*tls.Certificate, error)
	CheckWorkerCertificate(context.Context, string, *x509.Certificate) error
	TokenKeys(context.Context) (map[string]crypto.PublicKey, error)
}

// Deps are supplied by the program after the database has been migrated.
type Deps struct {
	DB           *database.Handle
	Log          *slog.Logger
	Authority    Authority
	Version      string
	WorkerOrigin string
	Now          func() time.Time
}

// Module is the worker lifecycle and its HTTP adapters.
type Module struct {
	store     *store.Store
	joins     *app.Joins
	auth      Authority
	version   string
	now       func() time.Time
	directory *management.Handler
	tokens    *management.TokenHandler
	protocol  *protocol.Handler
}

// New builds the worker APIs. WorkerOrigin is the HTTPS origin advertised in a
// join string. The serving program must supply the caller and TLS options below.
func New(deps Deps) (*Module, error) {
	if deps.DB == nil || deps.Log == nil || deps.Authority == nil || deps.Version == "" ||
		!workers.ValidWorkerOrigin(deps.WorkerOrigin) {
		return nil, errors.New("workers need a database, log, identity authority, version, and a valid HTTPS worker origin")
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}

	repository := store.New(deps.DB)
	m := &Module{
		store: repository, joins: app.NewJoins(repository, deps.Now),
		auth: deps.Authority, version: deps.Version, now: deps.Now,
	}
	var err error
	m.directory, err = management.New(management.Deps{Log: deps.Log, Workers: m})
	if err != nil {
		return nil, err
	}
	m.tokens, err = management.NewTokenHandler(management.TokenDeps{
		Log: deps.Log, Tokens: m, Authority: deps.Authority,
		Paste: func(token secrets.Bytes, trust []byte) (string, error) {
			bundle, err := deps.Authority.Bundle()
			if err != nil {
				return "", err
			}
			return (workers.JoinString{
				Address: deps.WorkerOrigin, TrustDomain: bundle.TrustDomain,
				TrustBundle: jsontext.Value(trust), JoinToken: workers.NewCredentialToken(string(token.Reveal())),
			}).Encode()
		},
	})
	if err != nil {
		return nil, err
	}
	m.protocol, err = protocol.NewHandler(protocol.Deps{
		Log: deps.Log, Reports: m,
		Join: &protocol.Join{Records: m, Proofs: proofs{auth: m.auth},
			Authority: deps.Authority, Version: m.version, Now: m.now},
	})
	if err != nil {
		return nil, err
	}

	return m, nil
}

// Migrations returns the workers and worker-token table definitions.
func Migrations() fs.FS { return store.Migrations() }

// RegisterHTTP registers management routes on the server's authenticated mux.
func (m *Module) RegisterHTTP(mux *http.ServeMux) {
	m.directory.RegisterHTTP(mux)
	m.tokens.RegisterHTTP(mux)
}

// WorkerHTTP returns a dedicated worker mux and its complete server options.
// Use these options on the worker listener to verify TLS and per-route proofs.
func (m *Module) WorkerHTTP(addresses []string) (*http.ServeMux, httpserver.Options) {
	mux := http.NewServeMux()
	m.protocol.RegisterHTTP(mux)
	config := spiffe.WorkerAPIConfig(func() spiffe.Bundle {
		bundle, _ := trustBundle(m.auth)
		return bundle
	}, func() (*tls.Certificate, error) {
		ctx, cancel := context.WithTimeout(context.Background(), httpserver.Timeout)
		defer cancel()
		return m.auth.ServerCertificate(ctx)
	})
	return mux, httpserver.Options{
		Addresses: addresses, TLS: config, Caller: m.protocol.Caller, BodyLimits: protocol.Limits(),
	}
}

// Worker returns a record for the worker protocol. A removed worker retains
// its lasting key so renewal can establish the identity before refusing it.
func (m *Module) Worker(ctx context.Context, id string) (workers.WorkerRecord, error) {
	record, err := m.store.ReadWorker(ctx, id)
	if errors.Is(err, workers.ErrWorkerNotFound) {
		_, removed, lookup := m.store.ReadWorkerKey(ctx, id)
		if lookup != nil && !errors.Is(lookup, workers.ErrWorkerNotFound) {
			return record, lookup
		}
		if removed {
			return record, workers.ErrRemoved
		}
	}
	return record, err
}

// LastingKey returns the registered key in PKIX form.
func (m *Module) LastingKey(ctx context.Context, id string) ([]byte, error) {
	key, _, err := m.store.ReadWorkerKey(ctx, id)
	return key, err
}

// Join consumes a join token once and returns the enrolled worker.
func (m *Module) Join(ctx context.Context, request protocol.Joining) (workers.WorkerRecord, error) {
	key, err := x509.ParsePKIXPublicKey(request.LastingKey)
	if err != nil {
		return workers.WorkerRecord{}, fmt.Errorf("read the worker's lasting key: %w", err)
	}

	record, err := m.joins.Join(ctx, workers.Join{
		TokenID: request.TokenID, LastingKey: key, Name: request.Name,
		Version: request.Version, OS: request.OS, Architecture: request.Architecture,
	})
	switch {
	case errors.Is(err, workers.ErrWorkerTokenRefused):
		return record, protocol.ErrTokenRefused
	case errors.Is(err, workers.ErrWorkerTokenUsed):
		return record, protocol.ErrTokenUsed
	default:
		return record, err
	}
}

// Report saves a worker's most recent report.
func (m *Module) Report(ctx context.Context, report workers.Report) error {
	return m.store.SaveReport(ctx, report, m.now())
}

func tokenRecord(token workers.WorkerToken) management.Token {
	return management.Token{
		ID: token.ID, CreatedAt: token.CreatedAt, ExpiresAt: token.ExpiresAt, UsedBy: token.WorkerID,
	}
}

// CreateWorkerToken creates an unsigned token record.
func (m *Module) CreateWorkerToken(ctx context.Context) (management.Token, error) {
	token, err := m.joins.CreateToken(ctx)
	return tokenRecord(token), err
}

// WorkerTokens lists the token records by creation time.
func (m *Module) WorkerTokens(ctx context.Context) ([]management.Token, error) {
	tokens, err := m.joins.ListTokens(ctx)
	if err != nil {
		return nil, err
	}
	found := make([]management.Token, 0, len(tokens))
	for _, token := range tokens {
		found = append(found, tokenRecord(token))
	}
	return found, nil
}

// DeleteWorkerToken invalidates an unused token.
func (m *Module) DeleteWorkerToken(ctx context.Context, id string) error {
	err := m.joins.DeleteToken(ctx, id)
	switch {
	case errors.Is(err, workers.ErrWorkerTokenNotFound):
		return management.ErrTokenNotFound
	case errors.Is(err, workers.ErrWorkerTokenUsed):
		return management.ErrTokenUsed
	default:
		return err
	}
}
