#!/bin/sh
set -e

VERSION=v0.1.2
MESSAGE="$(git log -1 --pretty=%s main)"

git push origin main
git tag -a "$VERSION" -m "$MESSAGE" main
git push origin "$VERSION"
