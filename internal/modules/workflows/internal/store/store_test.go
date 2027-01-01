// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/awerk/internal/modules/workflows"
	"go.tbhb.dev/awerk/internal/modules/workflows/awerkserver"
	"go.tbhb.dev/awerk/internal/modules/workflows/internal/domain"
	"go.tbhb.dev/awerk/internal/modules/workflows/internal/store"
	"go.tbhb.dev/awerk/internal/platform/database"
	"go.tbhb.dev/awerk/internal/platform/testutil/pgtest"
	"go.tbhb.dev/awerk/internal/platform/testutil/sqlitetest"
	"go.tbhb.dev/awerk/internal/platform/typeid"
	wire "go.tbhb.dev/awerk/sdk/go/workflows"
)

func TestWorkflowRepository(t *testing.T) {
	for name, open := range map[string]func(testing.TB, ...fs.FS) *database.DB{"sqlite": sqlitetest.Open, "postgresql": pgtest.Open} {
		t.Run(name, func(t *testing.T) {
			db := open(t, awerkserver.Migrations())
			handle := db.For("workflows")
			repo := store.New(handle)
			ctx := t.Context()
			if records, err := repo.List(ctx); err != nil || len(records) != 0 {
				t.Fatalf("new database: %v %v", records, err)
			}
			first := workflows.Workflow{ID: workflows.NewWorkflowID(time.Unix(1, 0), [10]byte{}), Name: "Release"}
			second := workflows.Workflow{ID: workflows.NewWorkflowID(time.Unix(2, 0), [10]byte{}), Name: "Build"}
			for _, item := range []workflows.Workflow{second, first} {
				if err := repo.Insert(ctx, item); err != nil {
					t.Fatal(err)
				}
			}
			if err := repo.Insert(ctx, first); err == nil {
				t.Fatal("accepted a repeated ID")
			}
			if err := repo.Insert(ctx, workflows.Workflow{ID: "worker_00000000000000000000000000", Name: "wrong"}); !errors.Is(err, typeid.ErrID) {
				t.Fatalf("wrong ID: %v", err)
			}
			if err := repo.Insert(ctx, workflows.Workflow{ID: first.ID, Name: " "}); !errors.Is(err, domain.ErrName) {
				t.Fatalf("blank name: %v", err)
			}
			got, err := repo.List(ctx)
			if err != nil || !slices.Equal(got, []workflows.Workflow{first, second}) {
				t.Fatalf("list: %v %v", got, err)
			}
			mux := http.NewServeMux()
			awerkserver.RegisterHTTP(mux, nil, handle)
			response := httptest.NewRecorder()
			mux.ServeHTTP(response, httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/workflows", nil))
			var list wire.WorkflowList
			if err := json.Unmarshal(response.Body.Bytes(), &list); err != nil || response.Code != http.StatusOK || !slices.Equal(list.Workflows, []wire.Workflow{{Id: string(first.ID), Name: first.Name}, {Id: string(second.ID), Name: second.Name}}) {
				t.Fatalf("response: %d %s", response.Code, response.Body)
			}
		})
	}
}
