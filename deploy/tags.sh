#!/bin/bash
# Prints the tag of an image: tags.sh saline|saline-embeddings
#
# The tag comes from the files that go into the image. A commit that changes none
# of them keeps the tag, so nothing is built and nothing restarts.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
case $1 in
  saline) files=(cmd internal go.mod go.sum .dockerignore deploy/saline.Dockerfile) ;;
  saline-embeddings) files=(deploy/embeddings.Dockerfile) ;;
  *) echo "unknown image $1" >&2; exit 2 ;;
esac
for file in "${files[@]}"; do git rev-parse "HEAD:$file"; done | git hash-object --stdin | cut -c1-12
