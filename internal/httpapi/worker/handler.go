// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/awerk/api"
	"go.tbhb.dev/awerk/internal/httpapi/apiwire"
	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/platform/problemdetails"
)

// ReportRoute is the worker report endpoint.
const ReportRoute = "POST /v1/worker-reports"

const bodyLimit = 64 << 10

var (
	_ StrictServerInterface = (*Handler)(nil)

	errIncomplete = errors.New("the worker API needs the worker reports, a log, " +
		"and what its callers join and prove themselves with")
)

// Reports saves a worker report.
type Reports interface {
	Report(context.Context, workers.Report) error
}

// Limits returns the most bytes of the body of each route, which the server of the
// mux has to hold before a handler reads anything.
func Limits() map[string]int64 {
	limits := make(map[string]int64)
	for pattern := range routeProofs() {
		limits[pattern] = bodyLimit
	}

	return limits
}

// Deps is what the handler calls.
type Deps struct {
	Reports Reports
	Log     *slog.Logger
	// Join is what a caller joins and proves itself with.
	Join *Join
}

// Join is what a worker needs to join, to renew its certificate, to prove who it
// is.
type Join struct {
	Records   Records
	Authority Authority
	Proofs    Proofs
	// Now is the clock that each proof is checked by.
	Now func() time.Time
	// Version is the server's version of awerk, which a worker has to have to be
	// ready.
	Version string
}

func (j *Join) complete() bool {
	return j.Records != nil && j.Authority != nil && j.Proofs != nil &&
		j.Now != nil && j.Version != ""
}

// Handler serves the worker API.
type Handler struct {
	reports  Reports
	join     *Join
	problems problemdetails.Errors
	guard    func(http.Handler) http.Handler
}

// NewHandler returns the handler.
func NewHandler(deps Deps) (*Handler, error) {
	if deps.Reports == nil || deps.Log == nil || deps.Join == nil || !deps.Join.complete() {
		return nil, errIncomplete
	}

	problems := problemdetails.Errors{Log: deps.Log}
	routes := make(map[string]apiwire.Route)

	for pattern, schema := range map[string]string{
		ReportRoute:  "WorkerReport",
		joinRoute:    "JoinRequest",
		renewalRoute: "RenewalRequest",
	} {
		routes[pattern] = apiwire.Route{
			Schema: "worker/v1/schemas/" + schema + ".yaml", Limit: bodyLimit, Refusal: nil,
		}
	}

	guard, err := apiwire.Guard(api.Schemas, routes, problems)
	if err != nil {
		return nil, fmt.Errorf("set up the worker API: %w", err)
	}

	return &Handler{
		reports: deps.Reports, join: deps.Join, problems: problems, guard: guard,
	}, nil
}

// RegisterHTTP adds the routes to mux. The server of the mux has to ask
// [Handler.Caller] about each request, because no route checks who calls, and to
// hold the [Limits].
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	strict := NewStrictHandlerWithOptions(
		h,
		[]StrictMiddlewareFunc{h.prove},
		StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  h.problems.Request,
			ResponseErrorHandlerFunc: h.problems.Response,
		},
	)

	_ = HandlerWithOptions(strict, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux,
		Middlewares:      []MiddlewareFunc{h.guard},
		ErrorHandlerFunc: h.problems.Request,
	})
}
