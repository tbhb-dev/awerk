// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package worker

import (
	"context"
	"errors"
	"net/http"

	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/platform/bytesize"
	"go.tbhb.dev/awerk/internal/platform/httpserver"
	"go.tbhb.dev/awerk/internal/platform/problemdetails"
	api "go.tbhb.dev/awerk/sdk/go/worker"
)

// workerOf returns the ID of the worker whose certificate makes the request.
func workerOf(ctx context.Context) (string, error) {
	caller, _ := httpserver.CallerFrom(ctx)
	if caller.ID == "" {
		return "", errNotProven
	}

	return caller.ID, nil
}

// ReportWorker saves a worker's report.
func (h *Handler) ReportWorker(
	ctx context.Context, request ReportWorkerRequestObject,
) (ReportWorkerResponseObject, error) {
	workerID, err := workerOf(ctx)
	if err != nil {
		return nil, err
	}

	report, err := reportOf(*request.Body)
	if err != nil {
		return nil, invalid()
	}

	report.ID = workerID

	if err := h.reports.Report(ctx, report); err != nil {
		return nil, failure(err)
	}

	return ReportWorker204Response{}, nil
}

func invalid() error {
	return problemdetails.New(http.StatusBadRequest, "InvalidRequest",
		"the request isn't valid")
}

// failure maps worker errors to problem responses.
func failure(err error) error {
	for _, known := range []struct {
		err          error
		status       int
		code, detail string
	}{
		{workers.ErrRunSuperseded, http.StatusConflict, "RunSuperseded", err.Error()},
		{workers.ErrRemoved, http.StatusForbidden, "WorkerRemoved", "somebody removed it"},
		{workers.ErrNameInUse, http.StatusConflict, "NameInUse", "another worker has this name"},
		{context.Canceled, http.StatusServiceUnavailable, "Cancelled", "the request was cancelled"},
	} {
		if errors.Is(err, known.err) {
			return problemdetails.New(known.status, known.code, known.detail)
		}
	}

	return err
}

// reportOf reads a report that fits its schema.
func reportOf(message api.WorkerReport) (workers.Report, error) {
	var (
		report           workers.Report
		total, available error
	)

	ready, labels := message.Conditions[0], message.Labels
	report.Version = message.Version
	report.Run, report.Sequence = int64(message.Run), message.Sequence
	report.OS, report.Architecture = labels.Os, labels.Architecture
	report.NotReadyReason = ready.Reason
	report.Capacity.CPUs = message.Capacity.Cpus
	report.Allocatable.CPUs = message.Allocatable.Cpus
	report.Capacity.MemoryBytes, total = bytesize.ParseBytes(message.Capacity.Memory)
	report.Allocatable.MemoryBytes, available = bytesize.ParseBytes(message.Allocatable.Memory)

	// A worker that isn't ready says why, and a ready one has no reason.
	if (ready.Status == api.WorkerReportConditionStatusTrue) != (ready.Reason == "") {
		return report, invalid()
	}

	return report, errors.Join(total, available)
}

func optional(text string) *string {
	if text == "" {
		return nil
	}

	return &text
}
