// SPDX-License-Identifier: Apache-2.0
// Copyright Tony Burns

package releasebundle_test

import (
	"cmp"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"strings"
	"testing"

	"github.com/sigstore/sigstore-go/pkg/testing/ca"
	"github.com/sigstore/sigstore-go/pkg/tlog"
	"google.golang.org/protobuf/encoding/protojson"

	protobundle "github.com/sigstore/protobuf-specs/gen/pb-go/bundle/v1"
	protocommon "github.com/sigstore/protobuf-specs/gen/pb-go/common/v1"
	protorekor "github.com/sigstore/protobuf-specs/gen/pb-go/rekor/v1"

	"go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/adapters/releasebundle"
	release "go.tbhb.dev/awerk/internal/modules/awerkdistrib/internal/domain"
)

const (
	workflow = "https://github.com/example/release-fixture/.github/workflows/release.yml@refs/heads/main"
	actions  = "https://token.actions.githubusercontent.com"
	archive  = "the archive"
)

// wantMismatch is sigstore-go's text for a certificate with another signer. Its
// order of checks decides that the SAN and issuer come before the commit, which
// the certificates of the virtual Sigstore don't have.
func wantMismatch(field, expected, actual string) string {
	return "expected " + field + ` value "` + expected + `", got "` + actual + `"`
}

// wantCommit is sigstore-go's text for a certificate with another commit, or with
// none, as in every certificate of the virtual Sigstore. That check is its last,
// so a test signature that gets there has passed all the others.
func wantCommit(expected, actual string) string {
	return `expected SourceRepositoryDigest to be "` + expected + `", got "` + actual + `"`
}

func check(t *testing.T, err error) {
	t.Helper()

	if err != nil {
		t.Fatal(err)
	}
}

// must keeps nilaway and the reader out of errors that fail the test anyway.
//
//nolint:ireturn // It returns what the caller passed in.
func must[T any](value T, err error) T {
	if err != nil {
		panic(err)
	}

	return value
}

// signing is what one .sigstore.json differs in from a good one.
type signing struct {
	identity, issuer, content string
	unlogged, altered         bool
}

// sign returns a .sigstore.json as a virtual Sigstore makes it. Without any
// field set, it is the release workflow's signature of the archive.
func sign(t *testing.T, sigstore *ca.VirtualSigstore, how signing) []byte {
	t.Helper()

	content := []byte(cmp.Or(how.content, archive))
	entity := must(
		sigstore.Sign(cmp.Or(how.identity, workflow), cmp.Or(how.issuer, actions), content),
	)

	sum := sha256.Sum256(content)
	signed := must(entity.SignatureContent()).Signature()

	if how.altered {
		signed[len(signed)-1] ^= 1
	}

	chain := []*protocommon.X509Certificate{
		{RawBytes: must(entity.VerificationContent()).Certificate().Raw},
	}
	material := &protobundle.VerificationMaterial{
		Content: &protobundle.VerificationMaterial_X509CertificateChain{
			X509CertificateChain: &protocommon.X509CertificateChain{Certificates: chain},
		},
		TimestampVerificationData: &protobundle.TimestampVerificationData{
			Rfc3161Timestamps: []*protocommon.RFC3161SignedTimestamp{
				{SignedTimestamp: must(entity.Timestamps())[0]},
			},
		},
		TlogEntries: nil,
	}

	if !how.unlogged {
		// The virtual Sigstore leaves out two fields that a real bundle has.
		entry := must(entity.TlogEntries())[0].TransparencyLogEntry()
		entry.KindVersion = &protorekor.KindVersion{Kind: "hashedrekord", Version: "0.0.1"}
		entry.InclusionPromise = &protorekor.InclusionPromise{
			SignedEntryTimestamp: must(sigstore.RekorSignPayload(tlog.RekorPayload{
				Body:           base64.StdEncoding.EncodeToString(entry.GetCanonicalizedBody()),
				IntegratedTime: entry.GetIntegratedTime(), LogIndex: entry.GetLogIndex(),
				LogID: hex.EncodeToString(entry.GetLogId().GetKeyId()),
			})),
		}
		material.TlogEntries = []*protorekor.TransparencyLogEntry{entry}
	}

	digest := &protocommon.HashOutput{Algorithm: protocommon.HashAlgorithm_SHA2_256, Digest: sum[:]}
	message := &protocommon.MessageSignature{MessageDigest: digest, Signature: signed}

	return must(protojson.Marshal(&protobundle.Bundle{
		MediaType:            "application/vnd.dev.sigstore.bundle+json;version=0.1",
		VerificationMaterial: material,
		Content:              &protobundle.Bundle_MessageSignature{MessageSignature: message},
	}))
}

// verifyCase is what one release and signature differ in from good ones.
type verifyCase struct {
	want      string
	strict    bool
	signing   signing
	signature []byte
	release   func(*release.Release)
}

func run(t *testing.T, sigstore *ca.VirtualSigstore, test verifyCase) {
	t.Helper()

	signature := sign(t, sigstore, test.signing)
	if test.signature != nil {
		signature = test.signature
	}

	signed := listed()
	if test.release != nil {
		test.release(&signed)
	}

	err := releasebundle.VerifyWith(sigstore, actions, workflow, test.strict, signed, signature)
	if (err == nil) != (test.want == "") ||
		(err != nil && !strings.Contains(err.Error(), test.want)) {
		t.Fatalf("got %v, want %q", err, test.want)
	}
}

func TestVerify(t *testing.T) {
	t.Parallel()

	sigstore := must(ca.NewVirtualSigstore())
	otherWorkflow := strings.Replace(workflow, "release.yml", "ci.yml", 1)
	otherBranch := strings.Replace(workflow, "main", "topic", 1)
	otherIssuer := "https://issuer.example"
	other := strings.Replace(workflow, "example", "someone", 1)
	commit := strings.Repeat("a", 40)

	//nolint:exhaustruct_v5 // A case names only what it changes.
	for title, test := range map[string]verifyCase{
		"no source commit": {want: wantCommit(commit, "")},
		"no platform": {want: "no linux_amd64", release: func(r *release.Release) {
			delete(r.Platforms, "linux_amd64")
		}},
		"empty digest": {want: "no SHA-256 digest", release: func(r *release.Release) {
			r.Platforms["linux_amd64"] = release.Platform{Address: "", Digest: "", Size: 1}
		}},
		"digest without sha256:": {want: "no SHA-256 digest", release: func(r *release.Release) {
			platform := r.Platforms["linux_amd64"]
			platform.Digest = strings.TrimPrefix(platform.Digest, "sha256:")
			r.Platforms["linux_amd64"] = platform
		}},
		"no signature":      {signature: []byte{}, want: "verify signature"},
		"altered signature": {signing: signing{altered: true}, want: "failed to verify"},
		"of another file":   {signing: signing{content: "another"}, want: "failed to verify"},
		"not logged":        {signing: signing{unlogged: true}, want: "log entries"},
		"no SCT":            {strict: true, want: "certificate timestamp"},
		"other workflow": {
			signing: signing{identity: otherWorkflow},
			want:    wantMismatch("SAN", workflow, otherWorkflow),
		},
		"other branch": {
			signing: signing{identity: otherBranch},
			want:    wantMismatch("SAN", workflow, otherBranch),
		},
		"other issuer": {
			signing: signing{issuer: otherIssuer},
			want:    wantMismatch("issuer", actions, otherIssuer),
		},
		"issuer that clears the screen": {
			signing: signing{issuer: otherIssuer + "\x1b[2J\u202e"},
			want:    wantMismatch("issuer", actions, otherIssuer+`\x1b[2J\u202e`),
		},
		"signer that the list names": {
			signing: signing{identity: other},
			want:    wantMismatch("SAN", workflow, other),
			release: func(r *release.Release) { r.Identity = other },
		},
	} {
		t.Run(title, func(t *testing.T) {
			t.Parallel()
			run(t, sigstore, test)
		})
	}
}

// A missing signer fails before a network request is needed.
func TestVerifyWithoutSigner(t *testing.T) {
	t.Parallel()

	err := releasebundle.New(t.TempDir(), "", "").Verify(t.Context(), listed(), "linux_amd64", nil)
	if err == nil || !strings.Contains(err.Error(), "awerk release signer is not configured") {
		t.Fatalf("got %v, want unconfigured signer", err)
	}
}

func listed() release.Release {
	sum := sha256.Sum256([]byte(archive))

	return release.Release{
		Version: "v1", Commit: strings.Repeat("a", 40), Sequence: 1, Identity: workflow,
		Platforms: map[string]release.Platform{"linux_amd64": {
			Address: "r/bundle@sha256:0", Digest: "sha256:" + hex.EncodeToString(sum[:]),
			Size: int64(len(archive)),
		}},
	}
}
