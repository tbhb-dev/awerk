// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/platform/database"
)

// LockWorkerByKey locks the row of the worker that nobody has removed and that
// has this lasting key, and returns its ID.
func (s *Store) LockWorkerByKey(ctx context.Context, key []byte) (string, error) {
	var found string

	err := s.scan(ctx, []any{&found},
		"SELECT id FROM workers WHERE lasting_public_key=$1 AND removed_at IS NULL"+
			s.db.ForUpdate(), key)
	if errors.Is(err, sql.ErrNoRows) {
		return "", workers.ErrWorkerNotFound
	}

	if err != nil {
		return "", fmt.Errorf("find the worker of a key: %w", err)
	}

	return s.db.PublicID("worker", found)
}

// AddJoinedWorker writes a worker with a lasting key from what it says about
// itself. added is false if another worker has its name or its key.
func (s *Store) AddJoinedWorker(
	ctx context.Context, report workers.Report, key []byte, at time.Time,
) (bool, error) {
	identifier, err := s.db.ID("worker", report.ID)
	if err != nil {
		return false, err
	}

	// It accepts neither a repeated name nor a repeated key.
	const insert = `INSERT INTO workers
		(id,name,revision,is_unschedulable,user_labels,os,architecture,version,
		worker_not_ready_reason,reported_at,updated_at,lasting_public_key)
		VALUES ($1,$2,1,false,'{}',$3,$4,$5,$6,$7,$8,$9)
		ON CONFLICT DO NOTHING RETURNING id`

	err = s.writeOne(ctx, sql.ErrNoRows, insert, identifier, report.Name,
		report.OS, report.Architecture, report.Version, report.NotReadyReason,
		s.db.TimeValue(time.Time{}), s.db.TimeValue(at), key)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("add the worker: %w", err)
	default:
		return true, nil
	}
}

// RenameWorker gives a locked worker the name that it joins with again. It fails
// with [workers.ErrNameInUse].
func (s *Store) RenameWorker(ctx context.Context, workerID, name string) error {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return err
	}

	err = s.writeOne(ctx, workers.ErrWorkerNotFound,
		"UPDATE workers SET name=$1, revision=revision+1, updated_at="+s.db.Now()+
			" WHERE id=$2 AND removed_at IS NULL RETURNING id", name, key)
	if _, repeated := s.db.UniqueViolation(err); repeated {
		return workers.ErrNameInUse
	}

	return err
}

// ReadWorkerKey returns a worker's lasting key, also of a removed one. It fails
// with [workers.ErrWorkerNotFound] without a row.
func (s *Store) ReadWorkerKey(ctx context.Context, workerID string) ([]byte, bool, error) {
	key, err := s.db.ID("worker", workerID)
	if err != nil {
		return nil, false, workers.ErrWorkerNotFound
	}

	var (
		lasting []byte
		removed database.Time
	)

	err = s.scan(ctx, []any{&lasting, &removed},
		"SELECT lasting_public_key, removed_at FROM workers WHERE id=$1", key)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, workers.ErrWorkerNotFound
	}

	if err != nil {
		return nil, false, fmt.Errorf("read the worker's key: %w", err)
	}

	return lasting, !removed.IsZero(), nil
}
