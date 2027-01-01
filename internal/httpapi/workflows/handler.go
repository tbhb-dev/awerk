// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workflows

import (
	"context"
	"log/slog"
	"net/http"

	model "go.tbhb.dev/awerk/internal/modules/workflows"
	"go.tbhb.dev/awerk/internal/platform/problemdetails"
	wire "go.tbhb.dev/awerk/sdk/go/workflows"
)

type Directory interface {
	List(context.Context) ([]model.Workflow, error)
}
type handler struct{ directory Directory }

var _ StrictServerInterface = handler{}

// RegisterHTTP adds the workflow routes to the server mux.
func RegisterHTTP(mux *http.ServeMux, log *slog.Logger, directory Directory) {
	problems := problemdetails.Errors{Log: log}

	server := NewStrictHandlerWithOptions(handler{directory: directory}, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  problems.Request,
		ResponseErrorHandlerFunc: problems.Response,
	})
	HandlerWithOptions(server, StdHTTPServerOptions{
		BaseURL: "", BaseRouter: mux, Middlewares: nil, ErrorHandlerFunc: problems.Request,
	})
}

func (h handler) ListWorkflows(
	ctx context.Context,
	_ ListWorkflowsRequestObject,
) (ListWorkflowsResponseObject, error) {
	rows, err := h.directory.List(ctx)
	if err != nil {
		return nil, err
	}
	items := make([]wire.Workflow, len(rows))
	for i, row := range rows {
		items[i] = wire.Workflow{Id: string(row.ID), Name: row.Name}
	}
	return ListWorkflows200JSONResponse{Workflows: items}, nil
}
