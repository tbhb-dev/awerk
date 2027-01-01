// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"

	"go.tbhb.dev/awerk/internal/modules/secrets"
	"go.tbhb.dev/awerk/internal/platform/database"
)

const recordColumns = `id, name, type, state, state_reason, version, revision,
	expires_at, expiry, created_at, rotated_at`

// InsertSecret creates a record with revision one. The caller supplies the ID.
func (s Store) InsertSecret(ctx context.Context, record secrets.Secret) error {
	key, err := s.db.ID("secret", record.ID)
	if err != nil {
		return fmt.Errorf("prepare secret: %w", err)
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return fmt.Errorf("insert secret: %w", err)
	}

	const query = `INSERT INTO secrets
		(id, name, type, state, version, expires_at, expiry)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (name) WHERE state <> 'deleted' DO NOTHING`

	values := []any{
		key, record.Name, record.Type, record.State, record.Version,
		s.db.TimeValue(record.ExpiresAt), record.Expiry,
	}

	result, err := querier.ExecContext(ctx, query, values...)
	if err != nil {
		return fmt.Errorf("insert secret: %w", err)
	}

	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("count inserted secrets: %w", err)
	}
	if count == 0 {
		return secrets.ErrNameTaken
	}

	return nil
}

// ReadSecret reads a record, deleted or not.
func (s Store) ReadSecret(ctx context.Context, identifier string) (secrets.Secret, error) {
	key, err := s.db.ID("secret", identifier)
	if err != nil {
		return secrets.Secret{}, err
	}

	querier, err := s.db.Querier(ctx)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("read secret: %w", err)
	}

	const query = "SELECT " + recordColumns + " FROM secrets WHERE id=$1"

	return s.scanSecret(querier.QueryRowContext(ctx, query, key))
}

// ListSecrets returns the records that aren't deleted, sorted by the bytes of their names.
func (s Store) ListSecrets(ctx context.Context) ([]secrets.Secret, error) {
	querier, err := s.db.Querier(ctx)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}

	const query = "SELECT " + recordColumns + " FROM secrets WHERE state<>'deleted'"

	rows, err := querier.QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("list secrets: %w", err)
	}

	defer func() { _ = rows.Close() }() // rows.Err has what matters.

	var records []secrets.Secret

	for rows.Next() {
		record, err := s.scanSecret(rows)
		if err != nil {
			return nil, err
		}

		records = append(records, record)
	}

	slices.SortFunc(records, func(a, b secrets.Secret) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})

	return records, errors.Join(rows.Err())
}

func (s Store) scanSecret(row interface{ Scan(dest ...any) error }) (secrets.Secret, error) {
	var (
		record                    secrets.Secret
		key                       string
		reason                    sql.NullString
		expires, created, rotated database.Time
	)

	err := row.Scan(&key, &record.Name, &record.Type, &record.State, &reason,
		&record.Version, &record.Revision, &expires, &record.Expiry, &created, &rotated)
	if errors.Is(err, sql.ErrNoRows) {
		return record, secrets.ErrNotFound
	}

	if err != nil {
		return record, fmt.Errorf("read secret: %w: %w", secrets.ErrSecretStoreUnavailable, err)
	}

	record.ID, err = s.db.PublicID("secret", key)
	record.StateReason = reason.String
	record.ExpiresAt, record.CreatedAt, record.RotatedAt = expires.Time, created.Time, rotated.Time

	return record, err
}
