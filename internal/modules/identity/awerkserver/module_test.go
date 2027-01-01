// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package awerkserver_test

import (
	"context"
	"crypto"
	"encoding/pem"
	"errors"
	"log/slog"
	"testing"

	"go.tbhb.dev/awerk/internal/modules/identity"
	"go.tbhb.dev/awerk/internal/modules/identity/awerkserver"
	"go.tbhb.dev/awerk/internal/modules/secrets"
	"go.tbhb.dev/awerk/internal/platform/database/sqlite"
	"go.tbhb.dev/awerk/internal/platform/ownership"
	"go.tbhb.dev/awerk/internal/platform/spiffe"
)

// noKeys stands for a secrets module on a computer without a store.
type noKeys struct{ secrets.ServerKeys }

func (noKeys) WriteServerKey(context.Context, string, secrets.Bytes) error {
	return secrets.ErrNoSecretStore
}

type held struct{}

func (held) Held(context.Context) error { return nil }

func (held) Release() error { return nil }

// deps opens a new database, as cmd/ does, and returns what the module gets.
func deps(t *testing.T) awerkserver.Deps {
	t.Helper()

	var none awerkserver.Deps

	opened, err := sqlite.Open(t.Context(), ":memory:", awerkserver.Migrations())
	if err != nil || opened == nil {
		t.Fatal(err)

		return none // For the nil analyzer.
	}

	t.Cleanup(func() { _ = opened.Close() })

	return awerkserver.Deps{
		Config: identity.DefaultConfig(), DB: opened.For("identity"),
		DeploymentID: opened.DeploymentID, Keys: noKeys{ServerKeys: nil},
		Hold: ownership.Hold{Lock: held{}, Path: "", Sole: true},
		Log:  slog.New(slog.DiscardHandler),
	}
}

func TestStart(t *testing.T) {
	t.Parallel()

	module, err := awerkserver.New(deps(t))
	if err != nil || module == nil {
		t.Fatal(err)

		return // For the nil analyzer.
	}

	_, err = module.Issuer().Bundle()
	if !errors.Is(err, identity.ErrNotStarted) {
		t.Error("before Start:", err)
	}

	err = module.Start(t.Context())
	if !errors.Is(err, identity.ErrNoKeyStore) {
		t.Error("Start() without a store:", err)
	}
}

func TestNewRefuses(t *testing.T) {
	t.Parallel()

	var none awerkserver.Deps

	_, err := awerkserver.New(none)
	if err == nil {
		t.Error("New took nothing")
	}

	silent := deps(t)
	silent.Log = nil

	_, err = awerkserver.New(silent)
	if err == nil {
		t.Error("New took no log")
	}

	invalid := deps(t)
	invalid.Config.TrustDomain = "spiffe://prod.example.com"

	_, err = awerkserver.New(invalid)
	if !errors.Is(err, identity.ErrInvalid) {
		t.Error("a trust domain with a scheme:", err)
	}
}

type memoryKeys map[string]secrets.Bytes

func (m memoryKeys) WriteServerKey(_ context.Context, name string, key secrets.Bytes) error {
	if _, exists := m[name]; exists {
		return secrets.ErrSecretExists
	}
	m[name] = key
	return nil
}

func (m memoryKeys) ReadServerKey(_ context.Context, name string) (secrets.Bytes, error) {
	key, exists := m[name]
	if !exists {
		return secrets.Bytes{}, secrets.ErrSecretNotFound
	}
	return key, nil
}

func (m memoryKeys) DeleteServerKey(_ context.Context, name string) error {
	delete(m, name)
	return nil
}

func (m memoryKeys) ListServerKeys(context.Context) ([]string, error) {
	names := make([]string, 0, len(m))
	for name := range m {
		names = append(names, name)
	}
	return names, nil
}

func TestWorkerIdentity(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	deps := deps(t)
	deps.Keys = make(memoryKeys)
	start := func() *awerkserver.Module {
		t.Helper()
		module, err := awerkserver.New(deps)
		if err != nil {
			t.Fatal(err)
		}
		if err := module.Start(ctx); err != nil {
			t.Fatal(err)
		}
		return module
	}

	issuer := start().Issuer()
	bundle, err := issuer.Bundle()
	if err != nil {
		t.Fatal(err)
	}
	domain, err := spiffe.ParseTrustDomain(bundle.TrustDomain)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := issuer.TrustBundle(ctx)
	if err != nil {
		t.Fatal(err)
	}
	trust, err := spiffe.ParseBundle(domain, encoded)
	if err != nil {
		t.Fatal(err)
	}

	const workerID, tokenID = "worker-test", "join-test"
	worker, err := spiffe.WorkerID(domain, workerID)
	if err != nil {
		t.Fatal(err)
	}
	key, request, err := spiffe.NewRequest()
	if err != nil {
		t.Fatal(err)
	}
	certificate, err := issuer.WorkerCertificate(ctx, workerID, secrets.NewBytes([]byte(request.Reveal())))
	if err != nil {
		t.Fatal(err)
	}
	// Issuance and client verification agree about the worker and its key.
	leaf := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificate.Raw})
	if _, err := spiffe.Issued(string(leaf), trust, worker, key); err != nil {
		t.Fatal(err)
	}

	token, err := issuer.JoinToken(ctx, tokenID)
	if err != nil {
		t.Fatal(err)
	}

	// A restart reads the same authority, certificate list, and token key.
	restarted := start().Issuer()
	if err := restarted.CheckWorkerCertificate(ctx, workerID, certificate); err != nil {
		t.Fatal(err)
	}
	keys, err := restarted.TokenKeys(ctx)
	if err != nil {
		t.Fatal(err)
	}
	join, err := spiffe.CheckJoinToken(
		spiffe.NewSecret("Bearer "+string(token.Value.Reveal())), domain,
		func(id string) (crypto.PublicKey, bool) { key, ok := keys[id]; return key, ok },
	)
	if err != nil || join.Subject.Part() != tokenID || join.ID != token.ID {
		t.Fatalf("join token did not verify after restart: %v", err)
	}

	if err := restarted.ForgetWorkerCertificates(ctx, workerID); err != nil {
		t.Fatal(err)
	}
	if err := issuer.CheckWorkerCertificate(ctx, workerID, certificate); !errors.Is(err, identity.ErrCertificateUnknown) {
		t.Fatalf("forgotten certificate: %v", err)
	}
}
