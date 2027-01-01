#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Run under the authorized release workflow after its signing identity is provisioned.
set -euo pipefail
shopt -s nullglob

dir=${1:?usage: sign-bundles.sh DIRECTORY CERTIFICATE_IDENTITY OIDC_ISSUER}
identity=${2:?supply the expected Sigstore certificate identity}
issuer=${3:?supply the expected OIDC issuer}

cd "$dir"
shasum -a 256 -c SHA256SUMS
archives=(awerk-*.tar.gz)
if ((${#archives[@]} == 0)); then
  echo "No release archives in $dir" >&2
  exit 1
fi
stage=$(mktemp -d .signatures.XXXXXX)
trap 'rm -rf "$stage"' EXIT
for archive in "${archives[@]}"; do
  proof="$stage/$archive.sigstore.json"
  cosign sign-blob --yes --bundle "$proof" "$archive"
  cosign verify-blob --bundle "$proof" \
    --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$archive"
done
mv "$stage"/*.sigstore.json .
