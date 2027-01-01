// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package app

import (
	"context"
	"fmt"
	"time"

	"go.tbhb.dev/awerk/internal/modules/identity"
	"go.tbhb.dev/awerk/internal/modules/identity/internal/domain"
	"go.tbhb.dev/awerk/internal/platform/idbytes"
	"go.tbhb.dev/awerk/internal/platform/spiffe"
	"go.tbhb.dev/awerk/internal/platform/typeid"
)

// JoinToken signs the join token of the worker token that the caller names.
func (i *Issuer) JoinToken(
	ctx context.Context, workerTokenID string,
) (identity.Token, error) {
	return i.sign(ctx, func(
		trustDomain spiffe.TrustDomain, tokenID string, now time.Time,
	) (domain.Claims, error) {
		subject, err := partyName(spiffe.WorkerTokenID, trustDomain, workerTokenID)
		if err != nil {
			return domain.Claims{}, err
		}

		audience, err := audienceName(trustDomain, spiffe.ServiceWorkerAPI)
		if err != nil {
			return domain.Claims{}, err
		}

		return domain.JoinClaims(subject.String(), audience.String(), tokenID, now), nil
	})
}

func (i *Issuer) sign(
	ctx context.Context,
	claim func(spiffe.TrustDomain, string, time.Time) (domain.Claims, error),
) (identity.Token, error) {
	i.mutex.Lock()
	defer i.mutex.Unlock()

	authority, err := i.started()
	if err != nil {
		return identity.Token{}, err
	}

	now := i.deps.Now()

	err = i.rotate(ctx, now)
	if err != nil {
		return identity.Token{}, err
	}

	tokenID := typeid.Suffix(now, idbytes.New())

	claims, err := claim(authority.trustDomain, tokenID, now)
	if err != nil {
		return identity.Token{}, fmt.Errorf("sign a token: %w", err)
	}

	err = i.deps.Lock.Held(ctx)
	if err != nil {
		return identity.Token{}, fmt.Errorf("sign a token: %w", err)
	}

	value, err := i.deps.PKI.Token(i.tokens.private, i.tokens.all[0].ID, claims.Set)
	if err != nil {
		return identity.Token{}, fmt.Errorf("sign a token: %w", err)
	}

	return identity.Token{Value: value, ID: tokenID, ExpiresAt: claims.Expires}, nil
}
