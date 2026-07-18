#!/bin/bash
# Builds, scans and pushes the images that the registry does not have yet. Takes
# REGISTRY and TRIVY, the scanner's image.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
for name in saline saline-embeddings; do
  image=$REGISTRY/$name:$(deploy/tags.sh "$name")
  if docker buildx imagetools inspect "$image" > /dev/null 2>&1; then
    echo "$image is there already"
    continue
  fi
  docker build --platform linux/arm64 --label "org.opencontainers.image.revision=$(git rev-parse HEAD)" \
    -f "deploy/${name#saline-}.Dockerfile" -t "$image" .
  # Stops the release if a serious flaw has a fix.
  docker run --rm -v /var/run/docker.sock:/var/run/docker.sock "$TRIVY" \
    image --quiet --scanners vuln --ignore-unfixed --severity HIGH,CRITICAL --exit-code 1 "$image"
  docker push "$image"
done
