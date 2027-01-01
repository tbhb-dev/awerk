// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package spiffe

import (
	"crypto"
	"time"

	"github.com/spiffe/go-spiffe/v2/bundle/jwtbundle"
	"github.com/spiffe/go-spiffe/v2/svid/jwtsvid"
)

// TokenKeys finds the public key of the server's token key with this kid.
type TokenKeys func(keyID string) (crypto.PublicKey, bool)

// JoinToken is what a join token says. The caller still has to check the worker's
// statement, and then the server's record of the token.
type JoinToken struct {
	Subject ID
	Expiry  time.Time
	// ID is the jti, for records only.
	ID string
}

// CheckJoinToken runs steps 1 to 4 of the checks of a join token on the
// Authorization header of a join. Step 5 is [CheckJoinStatement].
func CheckJoinToken(authorization Secret, domain TrustDomain, keys TokenKeys) (JoinToken, error) {
	svid, subject, err := checkToken(authorization, domain, ServiceWorkerAPI, KindWorkerToken, keys)
	if err != nil {
		return JoinToken{}, err
	}

	return JoinToken{Subject: subject, Expiry: svid.Expiry, ID: jti(svid)}, nil
}

// checkToken runs steps 1 to 4: form, signature with expiry and audience, one
// audience, and the kind of subject.
func checkToken(
	authorization Secret, domain TrustDomain, service Service, kind Kind, keys TokenKeys,
) (*jwtsvid.SVID, ID, error) {
	proof, err := bearerProof(authorization)
	if err != nil {
		return nil, ID{}, err
	}

	keyID, err := tokenKeyID(proof)
	if err != nil {
		return nil, ID{}, err
	}

	audience, err := Audience(domain, service)
	if err != nil {
		return nil, ID{}, refuse(CheckVerification)
	}

	authorities := map[string]crypto.PublicKey{}
	if key, ok := keys(keyID); ok {
		authorities[keyID] = key
	}

	// The bundle is for this trust domain only, so a subject of another one has no key.
	svid, err := jwtsvid.ParseAndValidate(
		proof,
		jwtbundle.FromJWTAuthorities(domain.domain, authorities),
		[]string{audience.String()},
	)
	if err != nil {
		// The library's error can quote claims, so it stays here.
		return nil, ID{}, refuse(CheckVerification)
	}

	if len(svid.Audience) != 1 {
		return nil, ID{}, refuse(CheckAudienceCount)
	}

	subject, err := ParseID(svid.ID.String())
	if err != nil || subject.kind != kind || subject.domain != domain {
		return nil, ID{}, refuse(CheckSubject)
	}

	return svid, subject, nil
}

// tokenKeyID checks the form of a token, with its three header fields and nothing
// else, and returns its kid.
func tokenKeyID(proof string) (string, error) {
	fields, err := header(proof)
	if err != nil {
		return "", err
	}

	keyID, ok := fields["kid"].(string)
	if !ok || keyID == "" || len(fields) != 3 || fields["alg"] != Algorithm ||
		fields["typ"] != TokenType {
		return "", refuse(CheckHeader)
	}

	return keyID, nil
}

func jti(svid *jwtsvid.SVID) string {
	id, _ := svid.Claims["jti"].(string)

	return id
}
