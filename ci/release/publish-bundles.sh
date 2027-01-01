#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Copyright Tony Burns

# Uploads the bundle layers only. Release descriptors and tags are separate.
set -euo pipefail
shopt -s nullglob

dir=${1:?usage: publish-bundles.sh DIRECTORY OCI_TAG CERTIFICATE_IDENTITY OIDC_ISSUER}
reference=${2:?supply the destination OCI tag}
identity=${3:?supply the expected Sigstore certificate identity}
issuer=${4:?supply the expected OIDC issuer}
verify="$(cd "$(dirname "$0")" && pwd)/verify-bundles.sh"
if [[ ! $reference =~ ^ghcr\.io/tbhb-dev/awerk-bundle:[A-Za-z0-9_][A-Za-z0-9_.-]{0,127}$ ]]; then
  echo "Expected ghcr.io/tbhb-dev/awerk-bundle with an explicit tag" >&2
  exit 1
fi

"$verify" "$dir" "$identity" "$issuer" >&2
cd "$dir"
layers=()
for archive in awerk-*.tar.gz; do
  layers+=("$archive:application/gzip" "$archive.sigstore.json:application/json")
done
digest=$(oras push --format 'go-template={{.digest}}' \
  --artifact-type application/vnd.tbhb.awerk.bundle.v1 "$reference" "${layers[@]}")
if [[ ! $digest =~ ^sha256:[0-9a-f]{64}$ ]]; then
  echo "Registry did not return a manifest digest" >&2
  exit 1
fi
# Keep the digest rather than the mutable tag when handing it to release metadata.
published="${reference%:*}@$digest"
pulled=$(mktemp -d)
trap 'rm -rf "$pulled"' EXIT
oras pull -o "$pulled" "$published" >&2
cp SHA256SUMS "$pulled/"
"$verify" "$pulled" "$identity" "$issuer" >&2
echo "$published"
