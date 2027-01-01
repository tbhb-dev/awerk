// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe_test

import (
	"crypto"
	"testing"
	"testing/synctest"
	"time"

	"go.tbhb.dev/awerk/internal/platform/spiffe"
)

func TestJoinStatementInsideAndOutsideSynctest(t *testing.T) {
	domain := prodTrustDomain(t)
	id, err := spiffe.WorkerTokenID(domain, "test-token")
	if err != nil {
		t.Fatal(err)
	}
	key, request, err := spiffe.NewRequest()
	if err != nil {
		t.Fatal(err)
	}

	verify := func(t *testing.T) {
		t.Helper()
		now := time.Now()
		statement, err := spiffe.SignStatement(key, id, request, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := spiffe.CheckJoinStatement(statement, spiffe.JoinToken{Subject: id},
			key.Reveal().(crypto.Signer).Public(), request, now); err != nil {
			t.Fatal(err)
		}
	}

	// Fill go-jose's shared encoders before a bubble can associate its locks with itself.
	verify(t)
	synctest.Test(t, verify)
	verify(t)
}
