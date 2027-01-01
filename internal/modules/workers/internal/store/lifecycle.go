// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"time"

	"go.tbhb.dev/awerk/internal/modules/workers"
)

// SaveReport replaces an earlier report without overwriting management fields.
func (s *Store) SaveReport(ctx context.Context, report workers.Report, at time.Time) error {
	id, err := s.db.ID("worker", report.ID)
	if err != nil {
		return workers.ErrRemoved
	}

	return s.InTx(ctx, func(ctx context.Context) error {
		found, err := s.oneWorker(ctx, workers.ErrRemoved, workerQuery+" AND id=$1"+s.db.ForUpdate(), id)
		if err != nil {
			return err
		}
		if report.Run < found.Run {
			return workers.ErrRunSuperseded
		}
		if !workers.Newer(report.Run, int64(report.Sequence), found.Run, int64(found.Sequence)) {
			return nil
		}

		const update = `UPDATE workers SET os=$1, architecture=$2, version=$3,
			capacity_cpus=$4, capacity_memory_bytes=$5, allocatable_cpus=$6, allocatable_memory_bytes=$7,
			worker_not_ready_reason=$8, report_run=$9, report_sequence=$10, reported_at=$11,
			updated_at=$11 WHERE id=$12 AND removed_at IS NULL RETURNING id`

		return s.writeOne(ctx, workers.ErrRemoved, update,
			report.OS, report.Architecture, report.Version,
			report.Capacity.CPUs, report.Capacity.MemoryBytes, report.Allocatable.CPUs,
			report.Allocatable.MemoryBytes, report.NotReadyReason, report.Run, report.Sequence,
			s.db.TimeValue(at), id)
	})
}

// Remove marks a worker removed only at the revision seen by the caller.
func (s *Store) Remove(ctx context.Context, workerID string, revision uint64, at time.Time) error {
	id, err := s.db.ID("worker", workerID)
	if err != nil {
		return workers.ErrStale
	}

	return s.writeOne(ctx, workers.ErrStale,
		`UPDATE workers SET removed_at=$1, updated_at=$1, revision=revision+1
			WHERE id=$2 AND revision=$3 AND removed_at IS NULL RETURNING id`,
		s.db.TimeValue(at), id, revision)
}
