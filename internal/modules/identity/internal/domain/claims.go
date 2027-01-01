// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package domain says what a token claims, and names a deployment whose operator gives
// no name. internal/platform/spiffe builds the IDs.
package domain

import (
	"fmt"
	"strings"
	"time"

	"go.tbhb.dev/awerk/internal/modules/identity"
	"go.tbhb.dev/awerk/internal/platform/typeid"
)

const trustDomainSuffix = ".awerk.internal"

// The names of a token's claims.
const (
	claimSubject  = "sub"
	claimAudience = "aud"
	claimIssuedAt = "iat"
	claimExpires  = "exp"
	claimTokenID  = "jti"
)

// Claims are what a token says, and when it ends.
type Claims struct {
	Set     map[string]any
	Expires time.Time
}

// DefaultTrustDomain is the name of a deployment whose operator gives none. The random
// part of the deployment's ID keeps two deployments apart.
func DefaultTrustDomain(deploymentID string) (string, error) {
	identifier, err := typeid.Parse("deployment", deploymentID)
	if err != nil {
		return "", fmt.Errorf("name the trust domain: %w", err)
	}

	return strings.TrimPrefix(identifier, "deployment_") + trustDomainSuffix, nil
}

// JoinClaims are the claims of a join token.
func JoinClaims(subject, audience, tokenID string, now time.Time) Claims {
	return claims(subject, audience, tokenID, now, identity.JoinTokenLifetime)
}

func claims(subject, audience, tokenID string, now time.Time, lifetime time.Duration) Claims {
	expires := time.Unix(now.Add(lifetime).Unix(), 0).UTC()

	return Claims{
		Set: map[string]any{
			claimSubject:  subject,
			claimAudience: []string{audience},
			claimIssuedAt: now.Unix(),
			claimExpires:  expires.Unix(),
			claimTokenID:  tokenID,
		},
		Expires: expires,
	}
}
