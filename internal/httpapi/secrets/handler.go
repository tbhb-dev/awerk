// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package secrets

import (
	"errors"
	"log/slog"
	"net/http"
	"time"

	"go.tbhb.dev/awerk/internal/modules/secrets"
	"go.tbhb.dev/awerk/internal/platform/apiroute"
	"go.tbhb.dev/awerk/internal/platform/problemdetails"
)

// A vendor's check takes up to 2 minutes, and the answer needs time after it.
const (
	newSecretLimit  = 3 * time.Minute
	newSecretAnswer = 15 * time.Second
)

var errDeps = errors.New("the handler of the group secrets needs a log and the secrets")

// Deps is what the program passes to the handler.
type Deps struct {
	Log     *slog.Logger
	Secrets secrets.Manager
}

// Handler answers the operations of the group secrets.
type Handler struct {
	deps     Deps
	problems problemdetails.Errors
	server   ServerInterface
}

var _ StrictServerInterface = (*Handler)(nil)

// New returns the handler of the group secrets.
func New(deps Deps) (*Handler, error) {
	if deps.Log == nil || deps.Secrets == nil {
		return nil, errDeps
	}

	handler := &Handler{deps: deps, problems: problemdetails.Errors{Log: deps.Log}, server: nil}
	handler.server = NewStrictHandlerWithOptions(handler, nil, StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  handler.problems.Request,
		ResponseErrorHandlerFunc: handler.fail,
	})

	return handler, nil
}

// RegisterHTTP adds the routes of the group to mux. They answer only a caller that the
// server of mux knows.
func (h *Handler) RegisterHTTP(mux *http.ServeMux) {
	HandlerWithOptions(h.server, StdHTTPServerOptions{
		BaseURL:     "",
		Middlewares: nil,
		BaseRouter: apiroute.Mux{
			ServeMux: mux,
			Problems: h.problems,
			Routes: map[string]apiroute.Route{
				"POST /api/v1/secrets": {
					Check: checkNewSecret, Limit: newSecretLimit, Answer: newSecretAnswer,
				},
			},
		},
		ErrorHandlerFunc: h.problems.Request,
	})
}
