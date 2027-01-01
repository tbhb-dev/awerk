// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

// Package releasebundle verifies signatures of release bundles.
package releasebundle

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/sigstore/sigstore-go/pkg/bundle"
	"github.com/sigstore/sigstore-go/pkg/root"
	"github.com/sigstore/sigstore-go/pkg/tuf"
	"github.com/sigstore/sigstore-go/pkg/verify"

	release "go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/domain"
)

var (
	errTrust       = errors.New("awerk release signer is not configured")
	errTrustedRoot = errors.New("get Sigstore's trusted root")
	errRelease     = errors.New("release can't be verified")
	errVerify      = errors.New("verify signature")
)

var fullCommit = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Verifier checks signatures. Its zero value turns no check off.
type Verifier struct {
	issuer, identity string
	trustDir         string // Keeps Sigstore's trusted root.
	// The rest is what tests replace. Without trusted, it takes Sigstore's.
	trusted root.TrustedMaterial
	// A virtual Sigstore issues no SCT. Nothing else sets this.
	noSCT bool
}

// New returns a verifier that keeps Sigstore's trusted root in trustDir.
func New(trustDir, issuer, identity string) Verifier {
	return Verifier{trustDir: trustDir, issuer: issuer, identity: identity}
}

// Verify checks that signature, the content of a .sigstore.json file, is the
// release workflow's on main, at the listed commit, for the digest that listed has
// for platform. It doesn't see the archive, so whoever downloads that checks its
// bytes against the same digest. It ignores the listed identity.
func (v Verifier) Verify(
	ctx context.Context, listed release.Release, platform string, signature []byte,
) error {
	if v.issuer == "" || v.identity == "" {
		return errTrust
	}

	bundle, found := listed.Platforms[platform]
	if !found {
		return fmt.Errorf("%w: no %s", errRelease, platform)
	}

	// First, so that a host without a trusted root does no other work.
	trusted, err := v.material(ctx)
	if err != nil {
		return err
	}

	sum, valid := parseDigest(bundle.Digest)
	if !valid {
		return fmt.Errorf("%w: no SHA-256 digest for %s", errRelease, platform)
	}

	return v.verifySignature(trusted, listed.Commit, sum, signature)
}

func (v Verifier) checks() []verify.VerifierOption {
	opts := []verify.VerifierOption{verify.WithTransparencyLog(1), verify.WithObserverTimestamps(1)}
	if !v.noSCT {
		opts = append(opts, verify.WithSignedCertificateTimestamps(1))
	}

	return opts
}

// material returns Sigstore's trusted root, or the one of a test.
//
//nolint:ireturn // sigstore-go takes this interface.
func (v Verifier) material(ctx context.Context) (root.TrustedMaterial, error) {
	if v.trusted != nil {
		return v.trusted, nil
	}

	loaded, err := trustedRoot(ctx, v.trustDir, tuf.DefaultMirror, tuf.DefaultRoot())
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errTrustedRoot, err)
	}

	return loaded, nil
}

func parseDigest(digest string) ([]byte, bool) {
	digits, prefixed := strings.CutPrefix(digest, "sha256:")
	sum, err := hex.DecodeString(digits)

	return sum, err == nil && prefixed && len(sum) == sha256.Size
}

// verifySignature needs only the archive's digest.
func (v Verifier) verifySignature(
	trusted root.TrustedMaterial,
	commit string,
	sum, signature []byte,
) error {
	if !fullCommit.MatchString(commit) {
		return fmt.Errorf("%w: expected a full release commit", errRelease)
	}

	return v.check(trusted, commit, sum, signature)
}

// check is the one check of a signature, for a release.
func (v Verifier) check(
	trusted root.TrustedMaterial, commit string, sum, signature []byte,
) error {
	var signed bundle.Bundle

	parseErr := signed.UnmarshalJSON(signature)
	checker, checkerErr := verify.NewVerifier(trusted, v.checks()...)
	certificate, signerErr := verify.NewShortCertificateIdentity(
		v.issuer, "", v.identity, "",
	)

	certificate.SourceRepositoryDigest = commit

	var result *verify.VerificationResult

	err := errors.Join(parseErr, checkerErr, signerErr)
	if err == nil {
		result, err = checker.Verify(&signed, verify.NewPolicy(
			verify.WithArtifactDigest("sha256", sum), verify.WithCertificateIdentity(certificate),
		))
	}

	if err != nil {
		return fmt.Errorf("%w: %s", errVerify, visible(err.Error()))
	}

	kind := result.Statement.GetPredicateType()
	if kind != "" {
		return fmt.Errorf("%w: expected an archive signature, got statement %q", errVerify, kind)
	}

	return nil
}

// visible writes out what a terminal would obey or hide. The text can quote a
// certificate that anybody got from Sigstore.
func visible(text string) string {
	var out strings.Builder

	for _, char := range text {
		if unicode.IsGraphic(char) {
			out.WriteRune(char)
		} else {
			out.WriteString(strings.Trim(strconv.QuoteRuneToASCII(char), "'"))
		}
	}

	return out.String()
}
