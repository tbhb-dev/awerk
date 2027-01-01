// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workerapi

import (
	"context"
	"net/http"

	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/platform/bytesize"
	api "go.tbhb.dev/awerk/sdk/go/worker"
	workerview "go.tbhb.dev/awerk/sdk/go/workers"
)

// Report sends one ordered readiness report through the current worker session.
func Report(ctx context.Context, client *api.ClientWithResponses, message workers.Report) error {
	status := api.WorkerReportConditionStatusTrue
	if message.NotReadyReason != "" {
		status = api.WorkerReportConditionStatusFalse
	}
	report := api.WorkerReport{
		Run: int(message.Run), Sequence: message.Sequence, Version: message.Version,
		Labels:      api.WorkerReportLabels{Os: message.OS, Architecture: message.Architecture},
		Capacity:    resources(message.Capacity),
		Allocatable: resources(message.Allocatable),
		Conditions: []api.WorkerReportCondition{{
			Type: api.WorkerReportConditionTypeReady, Status: status, Reason: message.NotReadyReason,
		}},
	}
	response, err := client.ReportWorkerWithResponse(ctx, report)
	if err != nil {
		return failed(err)
	}
	if response.StatusCode() != http.StatusNoContent {
		return unexpected(response.StatusCode())
	}
	return nil
}

func resources(size workers.WorkerResources) workerview.WorkerResources {
	return workerview.WorkerResources{Cpus: size.CPUs, Memory: bytesize.FormatBytes(size.MemoryBytes)}
}
