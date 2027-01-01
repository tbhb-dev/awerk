// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package awerkserver_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.tbhb.dev/awerk/internal/modules/secrets"
	"go.tbhb.dev/awerk/internal/modules/secrets/awerkserver"
	"go.tbhb.dev/awerk/internal/platform/database"
	"go.tbhb.dev/awerk/internal/platform/ownership"
	"go.tbhb.dev/awerk/internal/platform/testutil/sqlitetest"
)

type lock struct{ err error }

func (l lock) Held(context.Context) error { return l.err }
func (lock) Release() error               { return nil }

func fixture(t *testing.T, guard lock) (*awerkserver.Module, *database.Handle) {
	t.Helper()

	db := sqlitetest.Open(t, awerkserver.Migrations())
	deployment, err := db.DeploymentID(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	keyFile := filepath.Join(t.TempDir(), "fixture.key")
	key := base64.StdEncoding.EncodeToString(make([]byte, 32))
	if err := os.WriteFile(keyFile, []byte(key), 0o600); err != nil {
		t.Fatal(err)
	}

	handle := db.For("secrets")
	module, err := awerkserver.New(awerkserver.Deps{
		DB: handle, DeploymentID: deployment, KeyFile: keyFile,
		Hold: ownership.Hold{Lock: guard, Sole: guard.err == nil},
		Log:  slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	if err != nil {
		t.Fatal(err)
	}

	return module, handle
}

func TestStoresEncryptedDataAndRollsBackOnFailure(t *testing.T) {
	t.Parallel()

	module, handle := fixture(t, lock{})
	ctx := t.Context()
	manager := module.Facade()

	const token = "ghp_synthetic-fixture"
	request := secrets.NewSecret{
		Record: secrets.Secret{Name: "test-token", Type: secrets.GitHubToken},
		Data:   secrets.TextData("token", token),
	}

	if err := manager.Prepare(ctx, request.Record, false); err != nil {
		t.Fatal(err)
	}
	records, err := manager.List(ctx)
	if err != nil || len(records) != 0 {
		t.Fatalf("dry run wrote records: %#v, %v", records, err)
	}

	record, err := manager.Create(ctx, request)
	if err != nil || record.ID == "" || record.State != secrets.Ready || record.CreatedAt.IsZero() {
		t.Fatalf("create returned %#v, %v", record, err)
	}
	recordAgain, err := manager.View(ctx, record.ID)
	if err != nil || recordAgain != record {
		t.Fatalf("view returned %#v, %v", recordAgain, err)
	}

	query, err := handle.Querier(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var encrypted []byte
	if err := query.QueryRowContext(ctx, "SELECT value_sealed FROM secret_values").Scan(&encrypted); err != nil {
		t.Fatal(err)
	}
	if len(encrypted) == 0 || bytes.Contains(encrypted, []byte(token)) {
		t.Fatal("secret was not stored as ciphertext")
	}

	if _, err := manager.Create(ctx, request); !errors.Is(err, secrets.ErrNameTaken) {
		t.Fatalf("duplicate create returned %v", err)
	}

	_, err = query.ExecContext(ctx, `CREATE TRIGGER refuse_secret_value BEFORE INSERT ON secret_values
		BEGIN SELECT RAISE(ABORT, 'fixture refuses the value'); END`)
	if err != nil {
		t.Fatal(err)
	}

	request.Record.Name = "other-token"
	if _, err := manager.Create(ctx, request); !errors.Is(err, secrets.ErrSecretStoreUnavailable) {
		t.Fatalf("write with the trigger returned %v", err)
	}
	records, err = manager.List(ctx)
	if err != nil || !slices.Equal(records, []secrets.Secret{record}) {
		t.Fatalf("failed value insertion committed metadata: %#v, %v", records, err)
	}
}

func TestIdentityKeysStayApartFromRecords(t *testing.T) {
	t.Parallel()

	module, _ := fixture(t, lock{})
	ctx := t.Context()
	keys := module.ForIdentity()
	if _, leaked := module.Facade().(secrets.ServerKeys); leaked {
		t.Fatal("the metadata facade exposes server keys")
	}

	value := secrets.NewBytes([]byte("synthetic fixture"))
	if err := keys.WriteServerKey(ctx, "tls", value); err != nil {
		t.Fatal(err)
	}

	if err := keys.WriteServerKey(ctx, "tls", value); !errors.Is(err, secrets.ErrSecretExists) {
		t.Fatalf("duplicate key returned %v", err)
	}

	got, err := keys.ReadServerKey(ctx, "tls")
	if err != nil || !bytes.Equal(got.Reveal(), value.Reveal()) {
		t.Fatal("read did not return the stored key")
	}

	if records, err := module.Facade().List(ctx); err != nil || len(records) != 0 {
		t.Fatalf("server key appears in list: %#v, %v", records, err)
	}

	names, err := keys.ListServerKeys(ctx)
	if err != nil || !slices.Equal(names, []string{"tls"}) {
		t.Fatalf("list keys returned %v, %v", names, err)
	}
	if err := keys.DeleteServerKey(ctx, "tls"); err != nil {
		t.Fatal(err)
	}
	if _, err := keys.ReadServerKey(ctx, "tls"); !errors.Is(err, secrets.ErrSecretNotFound) {
		t.Fatalf("read after delete returned %v", err)
	}
}

func TestRejectsUnprovenHTTPCaller(t *testing.T) {
	t.Parallel()

	module, _ := fixture(t, lock{})
	mux := http.NewServeMux()
	if err := module.RegisterHTTP(mux); err != nil {
		t.Fatal(err)
	}

	for _, method := range []string{http.MethodGet, http.MethodPost} {
		response := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), method, "/api/v1/secrets", nil)
		mux.ServeHTTP(response, request)

		if response.Code != http.StatusForbidden {
			t.Errorf("%s returned %d, want %d", method, response.Code, http.StatusForbidden)
		}
	}
}
