// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go.tbhb.dev/awerk/internal/httpapi/worker"
	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/platform/httpserver"
	"go.tbhb.dev/awerk/internal/platform/osdrivers/folders/folderstest"
)

// reportSink records the state delivered by the report route. Join dependencies
// should only be used by their own routes.
type reportSink struct {
	worker.Records
	worker.Authority
	worker.Proofs
	saved chan workers.Report
}

func (s reportSink) Report(ctx context.Context, report workers.Report) error {
	select {
	case s.saved <- report:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestReportRoute(t *testing.T) {
	t.Parallel()

	const state = `{"run":2,"sequence":3,"version":"dev","labels":{"os":"linux","architecture":"amd64"},
		"capacity":{"cpus":2,"memory":"1GiB"},"allocatable":{"cpus":1,"memory":"512MiB"},
		"conditions":[{"type":"Ready","status":"False","reason":"NotPolling"}]}`
	const workerID = "test-worker"

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	reports := reportSink{saved: make(chan workers.Report, 3)}
	handler, err := worker.NewHandler(worker.Deps{
		Reports: reports, Log: log,
		Join: &worker.Join{Records: reports, Authority: reports, Proofs: reports,
			Now: time.Now, Version: "dev"},
	})
	if err != nil {
		t.Fatal(err)
	}

	mux := http.NewServeMux()
	handler.RegisterHTTP(mux)

	socket := filepath.Join(folderstest.Short(t), "worker.sock")
	server := httpserver.New(log, mux, httpserver.Options{
		Socket:     socket,
		BodyLimits: worker.Limits(),
		Caller: func(*http.Request) (httpserver.Caller, error) {
			return httpserver.Caller{ID: workerID}, nil
		},
	})

	ctx, cancel := context.WithCancel(t.Context())
	if err := server.Start(ctx); err != nil {
		cancel()
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- server.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Error(err)
		}
	})

	transport := &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return new(net.Dialer).DialContext(ctx, "unix", socket)
		},
	}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: 5 * time.Second}

	for _, row := range []struct {
		path, body string
		status     int
	}{
		{"/v1/worker-reports", state, http.StatusNoContent},
		{"/v1/worker-reports", strings.TrimSuffix(state, "}") + `,"instances":[]}`, http.StatusBadRequest},
		{"/v1/workload-instances/test/claim", "{}", http.StatusNotFound},
	} {
		response, err := client.Post("http://worker"+row.path, "application/json", strings.NewReader(row.body))
		if err != nil {
			t.Fatal(err)
		}

		body, err := io.ReadAll(response.Body)
		closeErr := response.Body.Close()
		if err != nil || closeErr != nil {
			t.Fatalf("%s: read error %v, close error %v", row.path, err, closeErr)
		}

		if response.StatusCode != row.status {
			t.Errorf("%s: got %d, want %d (%s)", row.path, response.StatusCode, row.status, body)
		}
	}

	select {
	case got := <-reports.saved:
		want := workers.Report{
			ID: workerID, Run: 2, Sequence: 3, Version: "dev", OS: "linux", Architecture: "amd64",
			Capacity:       workers.WorkerResources{CPUs: 2, MemoryBytes: 1 << 30},
			Allocatable:    workers.WorkerResources{CPUs: 1, MemoryBytes: 512 << 20},
			NotReadyReason: workers.NotPolling,
		}
		if got != want {
			t.Errorf("saved report = %+v, want %+v", got, want)
		}
	default:
		t.Fatal("the report was never saved")
	}

	if len(reports.saved) != 0 {
		t.Error("an invalid report was saved")
	}
}
