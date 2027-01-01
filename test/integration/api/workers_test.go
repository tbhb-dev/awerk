// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// The generated server of a group and its generated client, together.
package api_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"

	server "go.tbhb.dev/awerk/internal/httpapi/workers"
	sdk "go.tbhb.dev/awerk/sdk/go"
	"go.tbhb.dev/awerk/sdk/go/workers"
)

const (
	tag      = `"worker_a:2"`
	name     = "studio"
	workerID = "worker_a"
)

// fake is a server with one worker. It notes what each operation got.
type fake struct {
	server.StrictServerInterface // Nil, because answer replaces each of its methods.

	got []string
}

func studio(unschedulable bool) workers.Worker {
	var one workers.Worker

	one.Id, one.Name, one.Spec.Unschedulable = workerID, name, unschedulable

	return one
}

// answer takes the place of the methods, after the generated server has decoded the request into its object.
func (f *fake) answer(server.StrictHandlerFunc, string) server.StrictHandlerFunc {
	return func(_ context.Context, _ http.ResponseWriter, _ *http.Request, request any) (any, error) {
		switch request := request.(type) {
		case server.ListWorkersRequestObject:
			f.got = append(f.got, "list")

			return server.ListWorkers200JSONResponse{Workers: []workers.Worker{studio(false)}}, nil
		case server.GetWorkerRequestObject:
			return f.get(request.Ref), nil
		case server.UpdateWorkerRequestObject:
			return f.update(request), nil
		case server.RemoveWorkerRequestObject:
			return f.remove(request), nil
		case server.CordonWorkerRequestObject:
			f.got = append(f.got, "cordon", request.Ref, request.Params.IfMatch)

			return server.CordonWorker200JSONResponse{
				Body: studio(true), Headers: server.CordonWorker200ResponseHeaders{ETag: tag},
			}, nil
		case server.UncordonWorkerRequestObject:
			f.got = append(f.got, "uncordon", request.Ref, request.Params.IfMatch)

			return server.UncordonWorker200JSONResponse{
				Body: studio(false), Headers: server.UncordonWorker200ResponseHeaders{ETag: tag},
			}, nil
		default:
			return nil, fmt.Errorf("%w: %T", errors.ErrUnsupported, request)
		}
	}
}

func (f *fake) get(ref string) any {
	f.got = append(f.got, "get", ref)

	if ref != name {
		var missing server.GetWorkerdefaultApplicationProblemPlusJSONResponse

		missing.StatusCode, missing.Body.Code, missing.Body.Detail = http.StatusNotFound, "WorkerNotFound",
			"no such worker"

		return missing
	}

	return server.GetWorker200JSONResponse{
		Body:    studio(false),
		Headers: server.GetWorker200ResponseHeaders{ETag: tag},
	}
}

func (f *fake) update(request server.UpdateWorkerRequestObject) any {
	change := (*request.Body)[0]
	f.got = append(
		f.got,
		"update",
		request.Ref,
		request.Params.IfMatch,
		string(change.Op),
		change.Path,
		*change.Value,
	)

	return server.UpdateWorker200JSONResponse{
		Body: studio(false), Headers: server.UpdateWorker200ResponseHeaders{ETag: tag},
	}
}

func (f *fake) remove(request server.RemoveWorkerRequestObject) any {
	f.got = append(f.got, "remove", request.Ref, request.Params.IfMatch)

	if request.Params.IfMatch != tag {
		var refused server.RemoveWorkerdefaultApplicationProblemPlusJSONResponse

		refused.StatusCode, refused.Body.Code, refused.Body.Detail = http.StatusPreconditionFailed,
			"RevisionMismatch", "the worker changed"

		return refused
	}

	return server.RemoveWorker200JSONResponse{Id: workerID, Name: name}
}

// serve answers with the generated worker server on a Unix socket.
func serve(t *testing.T, handlers *fake) *workers.ClientWithResponses {
	t.Helper()

	transport := serveUnix(t, server.HandlerFromMux(server.NewStrictHandler(
		handlers, []server.StrictMiddlewareFunc{handlers.answer},
	), http.NewServeMux()))

	client, err := workers.NewClientWithResponses(
		transport.URL(),
		workers.WithHTTPClient(transport),
	)
	if err != nil {
		panic(err) // nilaway doesn't see that t.Fatal ends the test
	}

	return client
}

// reads calls the operations that change nothing.
func reads(ctx context.Context, t *testing.T, client *workers.ClientWithResponses) {
	t.Helper()

	list, err := client.ListWorkersWithResponse(ctx)
	if err != nil || list == nil || list.JSON200 == nil || len(list.JSON200.Workers) != 1 || list.JSON200.Workers[0].Name != name {
		t.Fatalf("list: %v", err)
	}

	got, err := client.GetWorkerWithResponse(ctx, name)
	if err != nil || got == nil || got.JSON200 == nil || got.JSON200.Id != workerID ||
		got.Headers200 == nil || got.Headers200.ETag != tag {
		t.Fatalf("get: %v", err)
	}
}

// changes calls the operations that change a worker.
func changes(ctx context.Context, t *testing.T, client *workers.ClientWithResponses) {
	t.Helper()

	value := "attic"

	changed, err := client.UpdateWorkerWithApplicationJSONPatchPlusJSONBodyWithResponse(ctx, name,
		&workers.UpdateWorkerParams{IfMatch: tag}, workers.UpdateWorkerRequest{
			{Op: workers.WorkerPatchOpAdd, Path: "/labels/room", Value: &value},
		})
	if err != nil || changed == nil || changed.JSON200 == nil || changed.JSON200.Name != name ||
		changed.Headers200 == nil || changed.Headers200.ETag != tag {
		t.Fatalf("update: %v", err)
	}

	closed, err := client.CordonWorkerWithResponse(
		ctx,
		name,
		&workers.CordonWorkerParams{IfMatch: tag},
	)
	if err != nil || closed == nil || closed.JSON200 == nil || !closed.JSON200.Spec.Unschedulable {
		t.Fatalf("cordon: %v", err)
	}

	open, err := client.UncordonWorkerWithResponse(
		ctx,
		name,
		&workers.UncordonWorkerParams{IfMatch: tag},
	)
	if err != nil || open == nil || open.JSON200 == nil || open.JSON200.Spec.Unschedulable {
		t.Fatalf("uncordon: %v", err)
	}
}

func TestEachOperation(t *testing.T) {
	t.Parallel()

	handlers := &fake{StrictServerInterface: nil, got: nil}
	client, ctx := serve(t, handlers), t.Context()

	reads(ctx, t, client)
	changes(ctx, t, client)

	removed, err := client.RemoveWorkerWithResponse(ctx, name, &workers.RemoveWorkerParams{IfMatch: tag})
	if err != nil || removed == nil || removed.JSON200 == nil ||
		removed.JSON200.Id != workerID || removed.JSON200.Name != name {
		t.Fatalf("remove: %v", err)
	}

	want := []string{
		"list", "get", name, "update", name, tag, "add", "/labels/room", "attic",
		"cordon", name, tag, "uncordon", name, tag, "remove", name, tag,
	}
	if !slices.Equal(handlers.got, want) {
		t.Errorf("the server got %q", handlers.got)
	}
}

// A problem comes back as an error that carries its status and detail.
func TestProblems(t *testing.T) {
	t.Parallel()

	client, ctx := serve(t, &fake{StrictServerInterface: nil, got: nil}), t.Context()

	_, err := client.GetWorkerWithResponse(ctx, "attic")

	problem, isProblem := errors.AsType[*sdk.Error](err)
	if !isProblem || problem.Status != http.StatusNotFound ||
		problem.Error() != "WorkerNotFound: no such worker" {
		t.Fatalf("got %v", err)
	}

	_, err = client.RemoveWorkerWithResponse(ctx, name, &workers.RemoveWorkerParams{IfMatch: `"worker_a:1"`})

	problem, isProblem = errors.AsType[*sdk.Error](err)
	if !isProblem || problem.Status != http.StatusPreconditionFailed ||
		problem.Error() != "RevisionMismatch: the worker changed" {
		t.Errorf("got %v", err)
	}
}
