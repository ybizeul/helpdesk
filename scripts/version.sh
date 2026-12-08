#!/usr/bin/env bash
set -euo pipefail

if desc=$(git describe --tags --long --match 'v*' 2>/dev/null); then
  without_hash="${desc%-g*}"
  commits="${without_hash##*-}"
  tag="${without_hash%-*}"
  semver="${tag#v}"
  if [ "$commits" = "0" ]; then
    echo "$semver"
  else
    echo "${semver}-${commits}"
  fi
else
  count=$(git rev-list --count HEAD 2>/dev/null || echo "0")
  echo "0.0.0-${count}"
fi
