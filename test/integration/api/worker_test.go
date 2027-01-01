// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package api_test

import (
	"context"
	"errors"
	"net/http"
	"reflect"
	"testing"
	"time"

	workerhttp "go.tbhb.dev/awerk/internal/httpapi/worker"
	sdk "go.tbhb.dev/awerk/sdk/go"
	"go.tbhb.dev/awerk/sdk/go/worker"
)

var errWrongRequest = errors.New("unexpected API request")

func reportClient(
	t *testing.T,
	timeout time.Duration,
	report func(context.Context, workerhttp.ReportWorkerRequestObject) (any, error),
) *worker.ClientWithResponses {
	t.Helper()

	answer := func(_ workerhttp.StrictHandlerFunc, _ string) workerhttp.StrictHandlerFunc {
		return func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
			req, ok := request.(workerhttp.ReportWorkerRequestObject)
			if !ok {
				return nil, errWrongRequest
			}

			return report(ctx, req)
		}
	}
	handler := workerhttp.HandlerFromMux(
		workerhttp.NewStrictHandler(nil, []workerhttp.StrictMiddlewareFunc{answer}), http.NewServeMux(),
	)
	transport := serveUnixWithTimeout(t, handler, timeout)
	client, err := worker.NewClientWithResponses(transport.URL(), worker.WithHTTPClient(transport))
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return client
}

func sampleReport() worker.WorkerReport {
	return worker.WorkerReport{
		Run:         3,
		Sequence:    1,
		Version:     "dev",
		Labels:      worker.WorkerReportLabels{Os: "linux", Architecture: "amd64"},
		Capacity:    worker.WorkerResources{Cpus: 8, Memory: "16GiB"},
		Allocatable: worker.WorkerResources{Cpus: 6, Memory: "12GiB"},
		Conditions: []worker.WorkerReportCondition{{
			Type:   worker.WorkerReportConditionTypeReady,
			Status: worker.WorkerReportConditionStatusTrue,
			Reason: "",
		}},
	}
}

func TestWorkerReportWithContextDeadline(t *testing.T) {
	t.Parallel()

	report := sampleReport()
	arrived := make(chan struct{})
	release := make(chan struct{})
	// The caller's deadline takes precedence over the shorter client default.
	client := reportClient(t, 50*time.Millisecond, func(
		ctx context.Context, request workerhttp.ReportWorkerRequestObject,
	) (any, error) {
		if !reflect.DeepEqual(request.Body, &report) {
			return nil, errWrongRequest
		}

		close(arrived)
		select {
		case <-release:
			return workerhttp.ReportWorker204Response{}, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	})

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	go func() {
		select {
		case <-arrived:
			time.Sleep(100 * time.Millisecond)
			close(release)
		case <-ctx.Done():
		}
	}()

	response, err := client.ReportWorkerWithResponse(ctx, report)
	if err != nil || response == nil || response.StatusCode() != http.StatusNoContent || len(response.Body) != 0 {
		t.Fatalf("report: response %v, error %v", response, err)
	}
}

func TestWorkerReportFromSupersededRun(t *testing.T) {
	t.Parallel()

	client := reportClient(t, 0, func(
		_ context.Context, _ workerhttp.ReportWorkerRequestObject,
	) (any, error) {
		var refused workerhttp.ReportWorker409ApplicationProblemPlusJSONResponse

		refused.Status, refused.Code, refused.Detail = http.StatusConflict, "RunSuperseded", "a newer run reported"

		return refused, nil
	})
	_, err := client.ReportWorkerWithResponse(t.Context(), sampleReport())
	problem, ok := errors.AsType[*sdk.Error](err)
	if !ok || problem.Status != http.StatusConflict || problem.Problem.Code != "RunSuperseded" {
		t.Fatalf("report: got %v", err)
	}
}
