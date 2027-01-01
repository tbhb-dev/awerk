// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"context"
	"time"

	domain "go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/platform/apiroute"
	"go.tbhb.dev/awerk/internal/platform/bytesize"
	sdk "go.tbhb.dev/awerk/sdk/go/workers"
)

// ListWorkers returns the workers by name.
func (h *Handler) ListWorkers(
	ctx context.Context, _ ListWorkersRequestObject,
) (ListWorkersResponseObject, error) {
	found, err := h.deps.Workers.List(ctx)
	if err != nil {
		return nil, err
	}

	list := sdk.WorkerList{Workers: make([]sdk.Worker, 0, len(found))}
	for _, one := range found {
		list.Workers = append(list.Workers, body(one))
	}

	return ListWorkers200JSONResponse(list), nil
}

// GetWorker returns one worker with the tag that a change to it needs. A report of the
// worker leaves the tag as it is.
func (h *Handler) GetWorker(
	ctx context.Context, request GetWorkerRequestObject,
) (GetWorkerResponseObject, error) {
	found, err := h.deps.Workers.Get(ctx, request.Ref)
	if err != nil {
		return nil, err
	}

	return GetWorker200JSONResponse{
		Body:    body(found),
		Headers: GetWorker200ResponseHeaders{ETag: entityTag(found.ID, found.Revision)},
	}, nil
}

// UpdateWorker changes the labels that people set, with a JSON Patch.
func (h *Handler) UpdateWorker(
	ctx context.Context, request UpdateWorkerRequestObject,
) (UpdateWorkerResponseObject, error) {
	identifier, revision, err := parseTag(request.Params.IfMatch)
	if err != nil {
		return nil, err
	}

	changes, err := labelChanges(*request.Body)
	if err != nil {
		return nil, err
	}

	found, err := h.deps.Workers.Label(ctx, request.Ref, identifier, revision, changes)
	if err != nil {
		return nil, err
	}

	return UpdateWorker200JSONResponse{
		Body:    body(found),
		Headers: UpdateWorker200ResponseHeaders{ETag: entityTag(found.ID, found.Revision)},
	}, nil
}

// RemoveWorker removes the worker that the caller last saw, which If-Match names.
func (h *Handler) RemoveWorker(
	ctx context.Context, request RemoveWorkerRequestObject,
) (RemoveWorkerResponseObject, error) {
	identifier, revision, err := parseTag(request.Params.IfMatch)
	if err != nil {
		return nil, err
	}

	removed, err := h.deps.Workers.Remove(ctx, request.Ref, identifier, revision)
	if err != nil {
		return nil, err
	}

	return RemoveWorker200JSONResponse{
		Id: removed.ID, Name: removed.Name,
	}, nil
}

// CordonWorker closes the worker that If-Match names to new work.
func (h *Handler) CordonWorker(
	ctx context.Context, request CordonWorkerRequestObject,
) (CordonWorkerResponseObject, error) {
	found, err := h.cordon(ctx, request.Ref, request.Params.IfMatch, true)
	if err != nil {
		return nil, err
	}

	return CordonWorker200JSONResponse{
		Body:    body(found),
		Headers: CordonWorker200ResponseHeaders{ETag: entityTag(found.ID, found.Revision)},
	}, nil
}

// UncordonWorker opens the worker that If-Match names to new work.
func (h *Handler) UncordonWorker(
	ctx context.Context, request UncordonWorkerRequestObject,
) (UncordonWorkerResponseObject, error) {
	found, err := h.cordon(ctx, request.Ref, request.Params.IfMatch, false)
	if err != nil {
		return nil, err
	}

	return UncordonWorker200JSONResponse{
		Body:    body(found),
		Headers: UncordonWorker200ResponseHeaders{ETag: entityTag(found.ID, found.Revision)},
	}, nil
}

func (h *Handler) cordon(
	ctx context.Context, ref, tag string, unschedulable bool,
) (domain.Worker, error) {
	identifier, revision, err := parseTag(tag)
	if err != nil {
		return domain.Worker{}, err
	}

	return h.deps.Workers.Cordon(ctx, ref, identifier, revision, unschedulable)
}

// body turns a worker into the answer of every route that shows one.
func body(one domain.Worker) sdk.Worker {
	size := func(resources domain.WorkerResources) sdk.WorkerResources {
		return sdk.WorkerResources{
			Cpus: resources.CPUs, Memory: bytesize.FormatBytes(resources.MemoryBytes),
		}
	}

	ready := sdk.WorkerCondition{
		Type:   sdk.WorkerConditionTypeReady,
		Status: sdk.WorkerConditionStatus(apiroute.Code(one.Ready.Status)), Reason: nil,
	}
	if one.Ready.Reason != "" {
		ready.Reason = &one.Ready.Reason
	}

	return sdk.Worker{
		Id: one.ID, Name: one.Name, Labels: one.Labels(),
		Spec: sdk.WorkerSpec{Unschedulable: one.Unschedulable},
		Status: sdk.WorkerStatus{
			Capacity: size(one.Capacity), Allocatable: size(one.Allocatable),
			Conditions: []sdk.WorkerCondition{ready},
			Version:    one.Version,
			ReportedAt: one.ReportedAt.UTC().Format(time.RFC3339),
		},
	}
}
