// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package awerkserver

import (
	"context"
	"errors"
	"maps"

	"go.tbhb.dev/awerk/internal/modules/workers"
	"go.tbhb.dev/awerk/internal/modules/workers/internal/domain"
)

func (m *Module) view(record workers.WorkerRecord) workers.Worker {
	return workers.Worker{WorkerRecord: record, Ready: record.ConditionAt(m.now(), m.version)}
}

// List returns active workers by name.
func (m *Module) List(ctx context.Context) ([]workers.Worker, error) {
	records, err := m.store.ListWorkers(ctx)
	if err != nil {
		return nil, err
	}
	found := make([]workers.Worker, 0, len(records))
	for _, record := range records {
		found = append(found, m.view(record))
	}
	return found, nil
}

// Get returns an active worker by name or ID.
func (m *Module) Get(ctx context.Context, ref string) (workers.Worker, error) {
	record, err := m.store.ReadWorker(ctx, ref)
	if err != nil {
		return workers.Worker{}, err
	}
	return m.view(record), nil
}

func (m *Module) seen(ctx context.Context, ref, id string, revision uint64) (workers.WorkerRecord, error) {
	record, err := m.store.ReadWorker(ctx, ref)
	if err == nil && (record.ID != id || record.Revision != revision) {
		err = workers.ErrStale
	}
	return record, err
}

// Label applies all label changes and preserves the revision for no-ops.
func (m *Module) Label(
	ctx context.Context, ref, id string, revision uint64, changes []workers.LabelChange,
) (workers.Worker, error) {
	record, err := m.seen(ctx, ref, id, revision)
	if err != nil {
		return workers.Worker{}, err
	}

	labels, err := domain.ChangeLabels(record.UserLabels, changes)
	if err != nil {
		return workers.Worker{}, err
	}
	if !maps.Equal(labels, record.UserLabels) {
		record, err = m.store.SetWorkerLabels(ctx, id, revision, labels)
		if err != nil {
			return workers.Worker{}, m.orGone(ctx, id, err)
		}
	}
	return m.view(record), nil
}

// Cordon changes whether a worker may take new work.
func (m *Module) Cordon(
	ctx context.Context, ref, id string, revision uint64, unschedulable bool,
) (workers.Worker, error) {
	record, err := m.seen(ctx, ref, id, revision)
	if err != nil {
		return workers.Worker{}, err
	}
	if record.Unschedulable != unschedulable {
		record, err = m.store.SetWorkerUnschedulable(ctx, id, revision, unschedulable)
		if err != nil {
			return workers.Worker{}, m.orGone(ctx, id, err)
		}
	}
	return m.view(record), nil
}

// Remove marks the specified revision removed and invalidates its reports.
func (m *Module) Remove(ctx context.Context, ref, id string, revision uint64) (workers.Removal, error) {
	record, err := m.seen(ctx, ref, id, revision)
	if err != nil {
		return workers.Removal{}, err
	}
	if err := m.store.Remove(ctx, id, revision, m.now()); err != nil {
		return workers.Removal{}, m.orGone(ctx, id, err)
	}
	return workers.Removal{ID: id, Name: record.Name}, nil
}

func (m *Module) orGone(ctx context.Context, id string, err error) error {
	if errors.Is(err, workers.ErrStale) {
		if _, lookup := m.store.ReadWorker(ctx, id); lookup != nil {
			return lookup
		}
	}
	return err
}
