// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle

import (
	"context"

	"github.com/sigstore/sigstore-go/pkg/root"

	release "go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/domain"
)

var TrustedRoot = trustedRoot //nolint:gochecknoglobals // It exports it to the tests.

// VerifyWith is Verify with another trusted root. A virtual Sigstore issues no
// SCT, so unless strict it does not ask for one.
func VerifyWith(
	trusted root.TrustedMaterial, issuer, identity string, strict bool, listed release.Release, signature []byte,
) error {
	local := Verifier{issuer: issuer, identity: identity, trusted: trusted, noSCT: !strict}

	return local.Verify(context.Background(), listed, "linux_amd64", signature)
}
