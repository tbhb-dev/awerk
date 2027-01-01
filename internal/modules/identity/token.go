// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package identity

import (
	"time"

	"go.tbhb.dev/awerk/internal/modules/secrets"
)

// Token is a signed token. ID is its jti, which an audit record can have, and Value prints
// as [secret].
type Token struct {
	Value     secrets.Bytes
	ID        string
	ExpiresAt time.Time
}
