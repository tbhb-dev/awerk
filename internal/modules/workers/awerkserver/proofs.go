// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package awerkserver

import (
	"context"
	"crypto"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"strings"
	"time"

	protocol "go.tbhb.dev/awerk/internal/httpapi/worker"
	"go.tbhb.dev/awerk/internal/modules/identity"
	"go.tbhb.dev/awerk/internal/modules/secrets"
	"go.tbhb.dev/awerk/internal/platform/spiffe"
)

func trustBundle(auth Authority) (spiffe.Bundle, error) {
	record, err := auth.Bundle()
	if err != nil {
		return spiffe.Bundle{}, err
	}
	domain, err := spiffe.ParseTrustDomain(record.TrustDomain)
	if err != nil {
		return spiffe.Bundle{}, err
	}
	return spiffe.NewBundle(domain, record.Sequence, record.Authorities...)
}

// proofs are the checks of internal/platform/spiffe, with the authority's keys and its
// list of certificates.
type proofs struct{ auth Authority }

// Certificate checks what the handshake hasn't: the certificate's end and ID at this
// request, and the list. The handshake has checked the authority's signature.
func (p proofs) Certificate(
	ctx context.Context, chain []*x509.Certificate, now time.Time,
) (string, error) {
	bundle, err := trustBundle(p.auth)
	if err != nil {
		return "", err
	}

	var connection tls.ConnectionState

	connection.PeerCertificates = chain

	worker, err := spiffe.WorkerAtRequest(&connection, bundle.TrustDomain(), now)
	if err != nil {
		return "", proofError(err)
	}

	err = p.auth.CheckWorkerCertificate(ctx, worker.Part(), chain[0])
	if errors.Is(err, identity.ErrCertificateUnknown) {
		return "", &protocol.RefusalError{
			Rule: protocol.RuleNotIssued, WorkerID: worker.Part(),
			Serial: chain[0].SerialNumber.Text(16),
		}
	}

	if err != nil {
		return "", err
	}

	return worker.Part(), nil
}

// JoinToken checks a join token, and returns the ID of its worker token.
func (p proofs) JoinToken(ctx context.Context, token string, _ time.Time) (string, error) {
	bundle, err := trustBundle(p.auth)
	if err != nil {
		return "", err
	}

	keys, err := p.auth.TokenKeys(ctx)
	if err != nil {
		return "", fmt.Errorf("read the token keys: %w", err)
	}

	// The check of the token reads the computer's clock, as the library does.
	checked, err := spiffe.CheckJoinToken(
		spiffe.NewSecret("Bearer "+token), bundle.TrustDomain(),
		func(keyID string) (crypto.PublicKey, bool) {
			key, found := keys[keyID]

			return key, found
		},
	)
	if err != nil {
		return "", proofError(err)
	}

	return checked.Subject.Part(), nil
}

// JoinStatement checks the statement of a join.
func (p proofs) JoinStatement(
	_ context.Context, statement, tokenID string, lastingKey crypto.PublicKey,
	certificateRequest secrets.Bytes, now time.Time,
) error {
	bundle, err := trustBundle(p.auth)
	if err != nil {
		return err
	}

	var token spiffe.JoinToken

	token.Subject, err = spiffe.WorkerTokenID(bundle.TrustDomain(), tokenID)
	if err != nil {
		return fmt.Errorf("name the worker token: %w", err)
	}

	err = spiffe.CheckJoinStatement(spiffe.NewSecret(statement), token, lastingKey,
		spiffe.NewSecret(string(certificateRequest.Reveal())), now)
	if err != nil {
		return proofError(err)
	}

	return nil
}

// Statement checks the statement of a renewal, and returns its worker.
func (p proofs) Statement(
	_ context.Context, statement string, certificateRequest secrets.Bytes, now time.Time,
	lastingKey func(workerID string) (crypto.PublicKey, error),
) (string, error) {
	bundle, err := trustBundle(p.auth)
	if err != nil {
		return "", err
	}

	worker, err := spiffe.CheckRenewalStatement(
		spiffe.NewSecret("Bearer "+statement), bundle.TrustDomain(),
		func(id spiffe.ID) (crypto.PublicKey, error) { return lastingKey(id.Part()) },
		spiffe.NewSecret(string(certificateRequest.Reveal())), now,
	)
	if err != nil {
		return "", proofError(err)
	}

	return worker.Part(), nil
}

// proofError maps a credential-free SPIFFE refusal to an HTTP proof error.
func proofError(err error) error {
	if refused, ok := errors.AsType[*spiffe.RefusalError](err); ok {
		words := strings.NewReplacer(",", "", " ", "-", "_", "-")

		return &protocol.RefusalError{
			Rule: words.Replace(string(refused.Check)), WorkerID: "", Serial: "",
		}
	}

	return err
}
