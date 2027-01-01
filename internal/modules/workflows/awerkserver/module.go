// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerkserver wires the workflow repository to its HTTP routes.
package awerkserver

import (
	"io/fs"
	"log/slog"
	"net/http"

	"go.tbhb.dev/awerk/internal/httpapi/workflows"
	"go.tbhb.dev/awerk/internal/modules/workflows/internal/store"
	"go.tbhb.dev/awerk/internal/platform/database"
)

func Migrations() fs.FS { return store.Migrations() }

func RegisterHTTP(mux *http.ServeMux, log *slog.Logger, db *database.Handle) {
	workflows.RegisterHTTP(mux, log, store.New(db))
}
