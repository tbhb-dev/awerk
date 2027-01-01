// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package awerkworker is what awerk-worker gets from the module of secrets: the
// system's store of secrets, for one item of its own at a time.
package awerkworker

import (
	"context"
	"fmt"

	"go.tbhb.dev/awerk/internal/modules/secrets/internal/adapters/secretstore"
	"go.tbhb.dev/awerk/internal/platform/osdrivers/secretstore/host"
)

// Module is the module of secrets in the worker. It writes, reads and deletes the
// item of a name, and lists nothing. A call that waits for a person ends after a
// time, and each error is one of the failures of a value store in secrets.
//
// The worker keeps its items in a separate namespace.
type Module struct{ values *secretstore.Store }

// New returns the module on this system's store. It asks the store for nothing.
func New() *Module { return &Module{secretstore.New(host.New())} }

// Write makes the new item of name, and never replaces one. A write without an
// answer in time fails, and may still finish later.
func (m *Module) Write(ctx context.Context, name string, value []byte) error {
	_, err := m.values.Put(ctx, "awerk-worker/"+name, value)
	if err != nil {
		return fmt.Errorf("write %s: %w", name, err)
	}

	return nil
}

// Read returns the item of name.
func (m *Module) Read(ctx context.Context, name string) ([]byte, error) {
	value, err := m.values.Get(ctx, "awerk-worker/"+name)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", name, err)
	}

	return value, nil
}

// Delete deletes the item of name. Deleting a missing item succeeds.
func (m *Module) Delete(ctx context.Context, name string) error {
	err := m.values.Delete(ctx, "awerk-worker/"+name)
	if err != nil {
		return fmt.Errorf("delete %s: %w", name, err)
	}

	return nil
}
