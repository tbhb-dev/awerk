// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package app keeps secret metadata and encrypted values together.
package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"slices"
	"time"

	secretdata "go.tbhb.dev/awerk/api/secrets/v1/data"
	"go.tbhb.dev/awerk/internal/modules/secrets"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/adapters/secretstore/encrypted"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/domain"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/store"
	"go.tbhb.dev/awerk/internal/platform/database"
	"go.tbhb.dev/awerk/internal/platform/ownership"
)

const maxSecretBytes = 32 << 10

// Provider validates and normalizes one kind of secret.
type Provider interface {
	Complete(secrets.Data) (secrets.Result, error)
	Check(context.Context, string, secrets.Data) (secrets.Account, error)
}

// Service stores records and values on one database handle.
type Service struct {
	db         *database.Handle
	records    store.Store
	values     *encrypted.Store
	deployment string
	providers  map[secrets.Type]Provider
	lock       ownership.Lock
}

var _ secrets.Manager = (*Service)(nil)

// New prepares a service for a migrated database.
func New(db *database.Handle, key encrypted.Key, deployment string, providers map[secrets.Type]Provider, lock ownership.Lock) *Service {
	records := store.New(db)

	return &Service{db, records, encrypted.New(records, key), deployment, providers, lock}
}

// List returns the visible records without their values.
func (s *Service) List(ctx context.Context) ([]secrets.Secret, error) {
	return s.records.ListSecrets(ctx)
}

// View reads the record of one visible secret.
func (s *Service) View(ctx context.Context, id string) (secrets.Secret, error) {
	record, err := s.records.ReadSecret(ctx, id)
	if err == nil && record.State == secrets.Deleted {
		return secrets.Secret{}, secrets.ErrNotFound
	}

	return record, err
}

// Prepare checks a creation request without writing its record or value.
func (s *Service) Prepare(ctx context.Context, record secrets.Secret, skipCheck bool) error {
	err := s.validate(record, skipCheck)
	if err != nil {
		return err
	}

	records, err := s.List(ctx)
	if err != nil {
		return err
	}

	for _, existing := range records {
		if existing.Name == record.Name {
			return secrets.ErrNameTaken
		}
	}

	if err = s.held(ctx); err != nil {
		return err
	}

	_, err = s.values.Status(ctx)

	return err
}

func (s *Service) held(ctx context.Context) error {
	if err := s.lock.Held(ctx); err != nil {
		return fmt.Errorf("%w: %w", secrets.ErrSecretStoreUnavailable, err)
	}

	return nil
}

func (s *Service) validate(record secrets.Secret, skipCheck bool) error {
	switch {
	case !slices.Contains(secrets.Types(), record.Type):
		return secrets.ErrUnknownType
	case s.providers[record.Type] == nil:
		return secrets.ErrTypeUnavailable
	case skipCheck && record.Type.NeedsCheck():
		return &secrets.Error{
			Code: secrets.ValueInvalid, Detail: "this type requires a check before it can be stored",
		}
	default:
		return domain.CheckName(record.Name)
	}
}

// Create validates a secret and writes its record and encrypted value in one transaction.
func (s *Service) Create(ctx context.Context, request secrets.NewSecret) (secrets.Secret, error) {
	var none secrets.Secret

	asked := request.Record
	if err := s.validate(asked, request.SkipCheck); err != nil {
		return none, err
	}
	if err := checkData(asked.Type, request.Data); err != nil {
		return none, err
	}

	provider := s.providers[asked.Type]
	result, err := provider.Complete(request.Data)
	if err != nil {
		return none, err
	}

	record := secrets.Secret{
		Name: asked.Name, Type: asked.Type,
		Value:    secrets.Value{Version: 1, State: secrets.Unchecked, Expiry: secrets.ExpiryUnknown},
		Revision: 1,
	}

	if !request.SkipCheck {
		account, err := provider.Check(ctx, "", result.Data)
		if err != nil {
			return none, err
		}
		record.State = secrets.Ready

		if !account.Expires.IsZero() {
			record.ExpiresAt, record.Expiry = account.Expires, secrets.ExpiryExact
		}
	}
	if record.ExpiresAt.IsZero() && !result.Expires.IsZero() {
		record.ExpiresAt, record.Expiry = result.Expires, secrets.ExpiryEstimated
	}

	data, err := result.Data.Encode()
	switch {
	case err != nil:
		return none, err
	case len(data) > maxSecretBytes:
		return none, secrets.ErrSecretTooLarge
	}

	var random [10]byte
	rand.Read(random[:])
	record.ID = secrets.NewID(time.Now(), random)
	key := domain.Key(s.deployment, record.ID, record.Version)
	if err := s.held(ctx); err != nil {
		return none, err
	}

	err = s.db.InTx(ctx, func(ctx context.Context) error {
		if err := s.records.InsertSecret(ctx, record); err != nil {
			return err
		}
		if _, err := s.values.Put(ctx, key, data); err != nil {
			return err
		}

		record, err = s.records.ReadSecret(ctx, record.ID)

		return err
	})
	if err != nil {
		return none, err
	}

	return record, nil
}

func checkData(kind secrets.Type, data secrets.Data) error {
	file, err := secretdata.Schemas.ReadFile(string(kind) + ".json")
	if err != nil {
		return errors.Join(secrets.ErrUnknownType, err)
	}

	schema, err := secrets.ParseSchema(file)
	if err != nil {
		return fmt.Errorf("check secret data: %w", err)
	}

	return schema.Check(data)
}
