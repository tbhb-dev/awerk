// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store persists workflow records in the server database.
package store

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"go.tbhb.dev/awerk/internal/modules/workflows"
	"go.tbhb.dev/awerk/internal/modules/workflows/internal/domain"
	"go.tbhb.dev/awerk/internal/platform/database"
)

//go:embed migrate
var migrations embed.FS

func Migrations() fs.FS {
	set, _ := fs.Sub(migrations, "migrate")
	return set
}

type Store struct{ db *database.Handle }

func New(db *database.Handle) *Store { return &Store{db: db} }

func (s *Store) Insert(ctx context.Context, workflow workflows.Workflow) error {
	row, err := domain.New(string(workflow.ID), workflow.Name)
	if err != nil {
		return err
	}
	key, err := s.db.ID(workflows.IDPrefix, string(row.ID))
	if err != nil {
		return err
	}
	return s.db.InTx(ctx, func(ctx context.Context) error {
		tx, err := s.db.Tx(ctx)
		if err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, "INSERT INTO workflows (id, name) VALUES ($1, $2)", key, row.Name); err != nil {
			return fmt.Errorf("insert workflow: %w", err)
		}
		return nil
	})
}

// List uses ID order on both databases, even when two names match.
func (s *Store) List(ctx context.Context) ([]workflows.Workflow, error) {
	q, err := s.db.Querier(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := q.QueryContext(ctx, "SELECT id, name FROM workflows ORDER BY id")
	if err != nil {
		return nil, fmt.Errorf("list workflows: %w", err)
	}
	defer rows.Close()
	result := []workflows.Workflow{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		public, err := s.db.PublicID(workflows.IDPrefix, id)
		if err != nil {
			return nil, err
		}
		row, err := domain.New(public, name)
		if err != nil {
			return nil, err
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
