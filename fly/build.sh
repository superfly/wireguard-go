#!/bin/bash
# Builds the deployctl bundle into $1: <commit>.tar.gz and HEAD, the layout
# .buildkite/pipeline.yml publishes to s3://flyio-builds/wireguard-go/<branch>/.
set -euo pipefail

out="$1"
# Buildkite's commit; git refuses a checkout another user owns in its container
commit="${BUILDKITE_COMMIT:-$(git rev-parse HEAD)}"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o "$work/wg1-go" .
cp fly/wg1-go.service fly/wg1-setup "$work/"
mkdir "$work/deploy"
cp fly/post-activate.sh "$work/deploy/"
chmod 0755 "$work/wg1-setup" "$work/deploy/post-activate.sh"

mkdir -p "$out"
tar -czf "$out/$commit.tar.gz" -C "$work" wg1-go wg1-go.service wg1-setup deploy/post-activate.sh
echo "$commit" > "$out/HEAD"
