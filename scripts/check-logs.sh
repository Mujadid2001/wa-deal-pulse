#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

pattern='slog\.[A-Za-z]+\([^)]*["'"'"'][^"'"'"']*(body|phone|token)[^"'"'"']*["'"'"']'
if matches=$(grep -rnE --include='*.go' --exclude='*_test.go' --exclude-dir=.git "$pattern" . 2>/dev/null); then
  echo "Found forbidden sensitive log attribute keys (body, phone, token):" >&2
  echo "$matches" >&2
  exit 1
fi
echo "log key check passed"
