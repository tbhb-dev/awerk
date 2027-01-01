// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package awerkserver_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"errors"
	"log/slog"
	"net/http/httptest"
	"testing"
	"time"

	worker "go.tbhb.dev/awerk/internal/httpapi/worker"
	"go.tbhb.dev/awerk/internal/modules/workers"
	server "go.tbhb.dev/awerk/internal/modules/workers/awerkserver"
	"go.tbhb.dev/awerk/internal/platform/database/sqlite"
)

type unusedAuthority struct{ server.Authority }

func TestWorkerLifecycle(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	db, err := sqlite.Open(ctx, ":memory:", server.Migrations())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	now := time.Now()
	m, err := server.New(server.Deps{
		DB: db.For("workers"), Log: slog.New(slog.DiscardHandler), Authority: unusedAuthority{},
		Version: "dev", WorkerOrigin: "https://worker.example.com", Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	_, options := m.WorkerHTTP([]string{"127.0.0.1:0"})
	if options.TLS == nil || options.Caller == nil || len(options.Open) != 0 {
		t.Fatal("worker listener is missing TLS or requires no proof")
	}
	requestWithoutProof := httptest.NewRequest("POST", "/v1/worker-reports", nil)
	requestWithoutProof.Pattern = worker.ReportRoute
	if _, err := options.Caller(requestWithoutProof); err == nil {
		t.Fatal("worker reports accepted a caller without a certificate")
	}
	token, err := m.CreateWorkerToken(ctx)
	if err != nil {
		t.Fatal(err)
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	request := worker.Joining{TokenID: token.ID, LastingKey: der, Name: "builder", Version: "dev",
		OS: "linux", Architecture: "arm64"}
	joined, err := m.Join(ctx, request)
	if err != nil || !joined.ReportedAt.IsZero() {
		t.Fatalf("join = %+v, %v", joined, err)
	}
	again, err := m.Join(ctx, request)
	if err != nil || again.ID != joined.ID {
		t.Fatalf("repeated join = %+v, %v", again, err)
	}
	listed, err := m.WorkerTokens(ctx)
	if err != nil || len(listed) != 1 || listed[0].UsedBy != joined.ID {
		t.Fatalf("worker tokens = %+v, %v", listed, err)
	}

	report := workers.Report{ID: joined.ID, Version: "dev", OS: "linux", Architecture: "arm64",
		Run: 2, Sequence: 2, Capacity: workers.WorkerResources{CPUs: 4}}
	if err := m.Report(ctx, report); err != nil {
		t.Fatal(err)
	}
	report.Sequence, report.Version = 1, "obsolete"
	if err := m.Report(ctx, report); err != nil {
		t.Fatal(err)
	}
	report.Run = 1
	if err := m.Report(ctx, report); !errors.Is(err, workers.ErrRunSuperseded) {
		t.Fatalf("report from previous run: %v", err)
	}

	ready, err := m.Get(ctx, request.Name)
	if err != nil || ready.Version != "dev" || ready.Ready.Status != workers.ReadyTrue ||
		ready.Sequence != 2 || ready.Revision != joined.Revision {
		t.Fatalf("reported worker = %+v, %v", ready, err)
	}
	labeled, err := m.Label(ctx, ready.Name, ready.ID, ready.Revision,
		[]workers.LabelChange{{Op: workers.LabelAdd, Key: "queue", Value: "build"}})
	if err != nil || labeled.UserLabels["queue"] != "build" || labeled.Revision <= ready.Revision {
		t.Fatalf("label worker = %+v, %v", labeled, err)
	}
	if _, err := m.Remove(ctx, ready.Name, ready.ID, ready.Revision); !errors.Is(err, workers.ErrStale) {
		t.Fatalf("stale remove: %v", err)
	}
	if _, err := m.Remove(ctx, labeled.Name, labeled.ID, labeled.Revision); err != nil {
		t.Fatal(err)
	}
	if err := m.Report(ctx, report); !errors.Is(err, workers.ErrRemoved) {
		t.Fatalf("removed worker report: %v", err)
	}
	if _, err := m.Join(ctx, request); !errors.Is(err, workers.ErrRemoved) {
		t.Fatalf("removed worker join replay: %v", err)
	}
}
