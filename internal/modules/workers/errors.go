// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package workers

import (
	"errors"
	"fmt"
)

// Error is a worker error with a fixed message.
type Error string

func (e Error) Error() string { return string(e) }

// ErrWorkerNotFound means that no worker has this name or ID, or that somebody removed it.
var ErrWorkerNotFound = errors.New("worker not found")

// ErrWorkerTokenNotFound means that no worker token has this ID.
var ErrWorkerTokenNotFound = errors.New("worker token not found")

// ErrWorkerTokenRefused means that nobody can join with this token: it has
// ended, somebody has deleted it, or there never was one.
var ErrWorkerTokenRefused = errors.New("worker token refused")

// ErrWorkerTokenUsed means that a worker has joined with the token already.
var ErrWorkerTokenUsed = errors.New("worker token used")

// WorkerTokenUsedError says which token somebody has used.
type WorkerTokenUsedError struct{ TokenID string }

func (e *WorkerTokenUsedError) Error() string {
	return fmt.Sprintf("%s: %s", ErrWorkerTokenUsed, e.TokenID)
}

// Unwrap makes the error an [ErrWorkerTokenUsed].
func (e *WorkerTokenUsedError) Unwrap() error { return ErrWorkerTokenUsed }

// ErrStale means that the worker with this ID isn't at this revision.
var ErrStale = errors.New("worker changed")

// ErrRemoved means that somebody removed the worker with this ID. It never comes back.
var ErrRemoved = errors.New("worker removed")

// ErrInvalidLabel means that a person can't make this change to any worker.
var ErrInvalidLabel = errors.New("invalid label change")

// ErrNoLabel means that a change replaces or removes a label that the worker lacks.
var ErrNoLabel = errors.New("no such label")

// ErrTooManyLabels means that the changes leave more labels than a worker may have.
var ErrTooManyLabels = errors.New("too many labels")

// ErrNameInUse means that another worker has this name.
var ErrNameInUse = errors.New("worker name in use")

// ErrRunSuperseded means that a newer run of this worker has reported.
var ErrRunSuperseded = errors.New("a newer run of the worker has reported")
