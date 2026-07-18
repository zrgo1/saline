#!/bin/bash
# Commits the chart, with the images of this commit, to the production branch.
# Takes REGISTRY. To undo a release, revert its commit on that branch.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"
commit=$(git rev-parse --short HEAD)
subject=$(git log -1 --format=%s)
saline=$(deploy/tags.sh saline)
embeddings=$(deploy/tags.sh saline-embeddings)

branch=$(mktemp -d)
trap 'git worktree remove --force "$branch"' EXIT
if git fetch --quiet origin production; then
  git worktree add --quiet --detach "$branch" FETCH_HEAD
else
  git worktree add --quiet --orphan -b production "$branch"
fi

rm -rf "$branch/chart"
cp -R deploy/chart "$branch/chart"
cat > "$branch/chart/images.yaml" <<YAML
# Written by deploy/release.sh.
api:
  image: {repository: $REGISTRY/saline, tag: "$saline"}
embeddings:
  image: {repository: $REGISTRY/saline-embeddings, tag: "$embeddings"}
YAML

git -C "$branch" add -A
if git -C "$branch" diff --cached --quiet; then
  echo "Nothing to release."
  exit
fi
git -C "$branch" -c user.name="github-actions[bot]" -c user.email="41898282+github-actions[bot]@users.noreply.github.com" \
  commit --quiet -m "Release $commit" -m "$subject"
git -C "$branch" push --quiet origin HEAD:refs/heads/production
echo "Released $commit."
