// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"

	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/platform/database"
)

// The rows of removed workers stay, and no read returns them.
const (
	// workerColumns are what scanWorker reads.
	workerColumns = `id,name,revision,is_unschedulable,user_labels,os,architecture,
	version,capacity_cpus,capacity_memory_bytes,allocatable_cpus,allocatable_memory_bytes,
	worker_not_ready_reason,reported_at,report_run,report_sequence`
	workerQuery = "SELECT " + workerColumns + " FROM workers WHERE removed_at IS NULL"
)

// ListWorkers returns the workers that nobody has removed, by name.
func (s *Store) ListWorkers(ctx context.Context) ([]workers.WorkerRecord, error) {
	var found []workers.WorkerRecord

	err := s.each(ctx, func(rows *sql.Rows) error {
		var row workerScan

		err := rows.Scan(row.targets()...)
		if err != nil {
			return fmt.Errorf("read worker: %w", err)
		}

		record, err := s.workerRecord(&row)
		found = append(found, record)

		return err
	}, workerQuery+" ORDER BY name")
	if err != nil {
		return nil, fmt.Errorf("list workers: %w", err)
	}

	return found, nil
}

// ReadWorker returns the worker with this name or ID, unless somebody removed it.
func (s *Store) ReadWorker(ctx context.Context, ref string) (workers.WorkerRecord, error) {
	// A name has no underscore and starts with a letter, so it's never an ID.
	query, value := workerQuery+" AND name=$1", ref

	key, err := s.db.ID("worker", ref)
	if err == nil {
		query, value = workerQuery+" AND id=$1", key
	}

	return s.oneWorker(ctx, workers.ErrWorkerNotFound, query, value)
}

// oneWorker reads the worker that a statement returns, and fails with none
// without one.
func (s *Store) oneWorker(
	ctx context.Context, none error, query string, args ...any,
) (workers.WorkerRecord, error) {
	var row workerScan

	err := s.scan(ctx, row.targets(), query, args...)
	if errors.Is(err, sql.ErrNoRows) {
		return workers.WorkerRecord{}, none
	}

	if err != nil {
		return workers.WorkerRecord{}, fmt.Errorf("read worker: %w", err)
	}

	return s.workerRecord(&row)
}

// workerScan reads workerColumns.
type workerScan struct {
	record   workers.WorkerRecord
	key      string
	labels   []byte
	reported database.Time
}

func (r *workerScan) targets() []any {
	record := &r.record
	all, free := &record.Capacity, &record.Allocatable

	return []any{
		&r.key, &record.Name, &record.Revision, &record.Unschedulable, &r.labels,
		&record.OS, &record.Architecture, &record.Version,
		&all.CPUs, &all.MemoryBytes, &free.CPUs, &free.MemoryBytes,
		&record.NotReadyReason, &r.reported, &record.Run, &record.Sequence,
	}
}

func (s *Store) workerRecord(row *workerScan) (workers.WorkerRecord, error) {
	record := row.record
	record.ReportedAt = row.reported.Time

	var err error

	record.ID, err = s.db.PublicID("worker", row.key)

	return record, errors.Join(err, json.Unmarshal(row.labels, &record.UserLabels))
}
