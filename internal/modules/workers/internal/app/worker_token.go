// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"
	"uuid"

	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/platform/typeid"
)

// WorkerTokenStore holds the records of worker tokens.
type WorkerTokenStore interface {
	InTx(context.Context, func(context.Context) error) error

	CreateWorkerToken(ctx context.Context, token workers.WorkerToken) error
	// ListWorkerTokens returns every token, the oldest first.
	ListWorkerTokens(ctx context.Context) ([]workers.WorkerToken, error)
	// LockWorkerToken locks a token inside InTx. It fails with
	// [workers.ErrWorkerTokenNotFound].
	LockWorkerToken(ctx context.Context, tokenID string) (workers.WorkerToken, error)
	// UseWorkerToken writes who has used a locked token that nobody had used.
	UseWorkerToken(ctx context.Context, token workers.WorkerToken) error
	// DeleteWorkerToken deletes a locked token.
	DeleteWorkerToken(ctx context.Context, tokenID string) error
}

// JoinStore is what worker tokens, the join and renewal read and write.
type JoinStore interface {
	WorkerTokenStore

	// LockWorkerByKey locks the worker that nobody has removed and that has this
	// lasting key, and returns its ID. It fails with [workers.ErrWorkerNotFound].
	LockWorkerByKey(ctx context.Context, key []byte) (string, error)
	// AddJoinedWorker writes a worker that has a lasting key and has sent no
	// report. added is false if another worker has the name or the key.
	AddJoinedWorker(ctx context.Context, report workers.Report, key []byte, at time.Time) (
		added bool, err error)
	// RenameWorker fails with [workers.ErrNameInUse].
	RenameWorker(ctx context.Context, workerID, name string) error
	// ReadWorker is that of the worker registry.
	ReadWorker(ctx context.Context, ref string) (workers.WorkerRecord, error)
	// ReadWorkerKey returns the lasting key of a worker, which is empty for one
	// that has none. It fails with [workers.ErrWorkerNotFound] without a row.
	ReadWorkerKey(ctx context.Context, workerID string) (key []byte, removed bool, err error)
}

// Joins creates worker tokens and lets workers join with them, on the server that
// holds the database lock.
type Joins struct {
	store JoinStore
	now   func() time.Time
}

// NewJoins takes the time from now.
func NewJoins(store JoinStore, now func() time.Time) *Joins {
	return &Joins{store: store, now: now}
}

// CreateToken makes a token that ends after [workers.WorkerTokenLifetime]. The
// caller signs its join token.
func (j *Joins) CreateToken(ctx context.Context) (workers.WorkerToken, error) {
	var token workers.WorkerToken

	// The databases keep microseconds, so the caller gets what they keep.
	token.CreatedAt = j.now().UTC().Truncate(time.Microsecond)
	token.ExpiresAt = token.CreatedAt.Add(workers.WorkerTokenLifetime)

	// A version 4 ID, which nobody can guess from the time.
	identifier, err := typeid.FromUUID("worker_token", uuid.NewV4().String())
	if err == nil {
		token.ID = identifier
		err = j.store.CreateWorkerToken(ctx, token)
	}

	if err != nil {
		return workers.WorkerToken{}, fmt.Errorf("create worker token: %w", err)
	}

	return token, nil
}

// ListTokens returns every worker token, the oldest first.
func (j *Joins) ListTokens(ctx context.Context) ([]workers.WorkerToken, error) {
	tokens, err := j.store.ListWorkerTokens(ctx)
	if err != nil {
		return nil, fmt.Errorf("list worker tokens: %w", err)
	}

	return tokens, nil
}

// DeleteToken deletes a token that nobody has used. For a used one, it fails with
// a [workers.WorkerTokenUsedError].
func (j *Joins) DeleteToken(ctx context.Context, tokenID string) error {
	err := j.store.InTx(ctx, func(ctx context.Context) error {
		token, err := j.store.LockWorkerToken(ctx, tokenID)

		switch {
		case err != nil:
			return err
		case !token.UsedAt.IsZero():
			return &workers.WorkerTokenUsedError{TokenID: token.ID}
		default:
			return j.store.DeleteWorkerToken(ctx, token.ID)
		}
	})
	if err != nil {
		return fmt.Errorf("delete worker token: %w", err)
	}

	return nil
}
