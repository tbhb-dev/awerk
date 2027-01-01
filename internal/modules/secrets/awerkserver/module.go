// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerkserver wires the secrets module into the server.
package awerkserver

import (
	"errors"
	"io/fs"
	"log/slog"
	"net/http"

	api "go.tbhb.dev/awerk/internal/httpapi/secrets"
	"go.tbhb.dev/awerk/internal/modules/secrets"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/adapters/githubapp"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/adapters/githubtoken"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/adapters/secretstore/encrypted"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/adapters/sshkey"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/app"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/store"
	"go.tbhb.dev/awerk/internal/platform/database"
	"go.tbhb.dev/awerk/internal/platform/httpserver"
	"go.tbhb.dev/awerk/internal/platform/ownership"
	"go.tbhb.dev/awerk/internal/platform/problemdetails"
)

// Deps wires a migrated database and an explicitly configured encryption key.
type Deps struct {
	DB           *database.Handle
	DeploymentID string
	KeyFile      string
	Hold         ownership.Hold
	Log          *slog.Logger
}

// Module is the server's secrets module.
type Module struct {
	service *app.Service
	log     *slog.Logger
}

// Migrations returns the SQLite and PostgreSQL schemas owned by this module.
func Migrations() fs.FS { return store.Migrations() }

// New opens the configured key and prepares the module. It never creates a key.
func New(deps Deps) (*Module, error) {
	if deps.DB == nil || deps.DeploymentID == "" || deps.Log == nil || deps.Hold.Lock == nil {
		return nil, errors.New("secrets needs a database, its deployment ID, its lock, and a log")
	}
	if deps.KeyFile == "" {
		return nil, secrets.ErrNoSecretStore
	}

	key, err := encrypted.ReadKey(deps.KeyFile)
	if err != nil {
		return nil, err
	}

	providers := map[secrets.Type]app.Provider{
		secrets.GitHubApp:   githubapp.New(),
		secrets.GitHubToken: githubtoken.New(),
		secrets.SSHKey:      sshkey.New(),
	}

	return &Module{service: app.New(deps.DB, key, deps.DeploymentID, providers, deps.Hold.Lock), log: deps.Log}, nil
}

// Expose only the methods on the declared port, even to a caller that asserts types.
type management interface{ secrets.Manager }
type manager struct{ management }

type serverKeys interface{ secrets.ServerKeys }
type keys struct{ serverKeys }

// Facade exposes only secret metadata and creation.
func (m *Module) Facade() secrets.Manager { return manager{m.service} }

// ForIdentity exposes the server keys to the identity module.
func (m *Module) ForIdentity() secrets.ServerKeys { return keys{m.service} }

// RegisterHTTP mounts secrets routes that require the server user's Unix socket.
func (m *Module) RegisterHTTP(mux *http.ServeMux) error {
	handler, err := api.New(api.Deps{Log: m.log, Secrets: m.Facade()})
	if err != nil {
		return err
	}

	routes := http.NewServeMux()
	handler.RegisterHTTP(routes)
	localOnly := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := httpserver.SocketUser(r); err != nil {
			problemdetails.Errors{Log: m.log}.Response(w, r, err)
			return
		}
		routes.ServeHTTP(w, r)
	})

	mux.Handle("GET /api/v1/secrets", localOnly)
	mux.Handle("POST /api/v1/secrets", localOnly)
	mux.Handle("GET /api/v1/secrets/{id}", localOnly)

	return nil
}
