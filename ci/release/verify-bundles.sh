#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

set -euo pipefail
shopt -s nullglob

dir=${1:?usage: verify-bundles.sh DIRECTORY CERTIFICATE_IDENTITY OIDC_ISSUER}
identity=${2:?supply the expected Sigstore certificate identity}
issuer=${3:?supply the expected OIDC issuer}

cd "$dir"
shasum -a 256 -c SHA256SUMS
archives=(awerk-*.tar.gz)
if ((${#archives[@]} == 0)); then
  echo "No release archives in $dir" >&2
  exit 1
fi
for archive in "${archives[@]}"; do
  cosign verify-blob --bundle "$archive.sigstore.json" \
    --certificate-identity "$identity" --certificate-oidc-issuer "$issuer" "$archive"
done
