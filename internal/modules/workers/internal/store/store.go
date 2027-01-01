// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package store keeps the records of workers in the
// server's database, SQLite or PostgreSQL. A method locks, reads or writes. What
// to write is for the use cases to ask the domain.
package store

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"

	"go.tbhb.dev/awerk/internal/platform/database"
)

// Store is the module's database records.
type Store struct{ db *database.Handle }

// New returns the store using the workers module's database handle.
func New(handle *database.Handle) *Store { return &Store{db: handle} }

//go:embed migrate
var migrations embed.FS

// Migrations are the module's set for [database.Collect].
func Migrations() fs.FS {
	set, _ := fs.Sub(migrations, "migrate") // Only a bad name fails.

	return set
}

// InTx runs fn inside a worker transaction.
func (s *Store) InTx(ctx context.Context, fn func(context.Context) error) error {
	return s.db.InTx(ctx, fn)
}

// scan reads the one row of a query into targets. It returns [sql.ErrNoRows]
// without one.
func (s *Store) scan(ctx context.Context, targets []any, query string, args ...any) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	err = querier.QueryRowContext(ctx, query, args...).Scan(targets...)
	if err != nil {
		return fmt.Errorf("read a row: %w", err)
	}

	return nil
}

// exec runs one statement that writes.
func (s *Store) exec(ctx context.Context, query string, args ...any) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	_, err = querier.ExecContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("write: %w", err)
	}

	return nil
}

// writeOne runs a statement that returns the ID of the row that it writes, and
// fails with none if there's no row.
func (s *Store) writeOne(ctx context.Context, none error, query string, args ...any) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	return errors.Join(database.WriteOne(querier.QueryRowContext(ctx, query, args...), none))
}

// each calls read for every row of a query.
func (s *Store) each(
	ctx context.Context, read func(*sql.Rows) error, query string, args ...any,
) error {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("reach the database: %w", err)
	}

	rows, err := querier.QueryContext(ctx, query, args...)
	if err != nil {
		return fmt.Errorf("list rows: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	for rows.Next() {
		err = read(rows)
		if err != nil {
			return err
		}
	}

	return errors.Join(rows.Err())
}
