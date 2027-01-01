// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package domain_test

import (
	"errors"
	"maps"
	"slices"
	"testing"
	"time"

	"go.tbhb.dev/awerk/internal/modules/identity/internal/domain"
	"go.tbhb.dev/awerk/internal/platform/typeid"
)

func TestDefaultTrustDomain(t *testing.T) {
	t.Parallel()

	suffix := typeid.Suffix(time.Unix(1, 0), [10]byte{1})

	name, err := domain.DefaultTrustDomain("deployment_" + suffix)
	if err != nil || name != suffix+".awerk.internal" {
		t.Errorf("DefaultTrustDomain() = %q, %v", name, err)
	}

	_, err = domain.DefaultTrustDomain("")
	if !errors.Is(err, typeid.ErrID) {
		t.Error("a deployment without an ID:", err)
	}
}

func TestJoinClaims(t *testing.T) {
	t.Parallel()

	join := domain.JoinClaims("sub", "aud", "jti", time.Unix(1000, 0))
	names := slices.Sorted(maps.Keys(join.Set))

	if join.Expires.Unix() != 1300 ||
		!slices.Equal(names, []string{"aud", "exp", "iat", "jti", "sub"}) {
		t.Errorf("JoinClaims() = %+v", join)
	}
}

// wanted is a workload's token with these fields.
