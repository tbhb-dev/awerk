// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"strings"

	"go.tbhb.dev/awerk/internal/modules/secrets"
	"go.tbhb.dev/awerk/internal/modules/secrets/internal/domain"
)

var _ secrets.ServerKeys = (*Service)(nil)

// WriteServerKey stores a new server key without replacing an existing key.
func (s *Service) WriteServerKey(ctx context.Context, name string, key secrets.Bytes) error {
	if err := s.held(ctx); err != nil {
		return err
	}

	_, err := s.values.Put(ctx, domain.ServerKey(s.deployment, name), key.Reveal())

	return err
}

// ReadServerKey reads one server key.
func (s *Service) ReadServerKey(ctx context.Context, name string) (secrets.Bytes, error) {
	if err := s.held(ctx); err != nil {
		return secrets.Bytes{}, err
	}

	value, err := s.values.Get(ctx, domain.ServerKey(s.deployment, name))
	if err != nil {
		return secrets.Bytes{}, err
	}

	return secrets.NewBytes(value), nil
}

// DeleteServerKey removes a server key.
func (s *Service) DeleteServerKey(ctx context.Context, name string) error {
	if err := s.held(ctx); err != nil {
		return err
	}

	return s.values.Delete(ctx, domain.ServerKey(s.deployment, name))
}

// ListServerKeys returns the server key names without the deployment prefix.
func (s *Service) ListServerKeys(ctx context.Context) ([]string, error) {
	if err := s.held(ctx); err != nil {
		return nil, err
	}

	prefix := domain.ServerKey(s.deployment, "")
	items, err := s.values.List(ctx, prefix)
	if err != nil {
		return nil, err
	}

	for i, item := range items {
		items[i] = strings.TrimPrefix(item, prefix)
	}

	return items, nil
}
