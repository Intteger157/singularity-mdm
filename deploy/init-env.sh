#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
umask 077
set -C
if [[ -e .env ]]; then
  echo "Keeping existing deploy/.env" >&2
  exit 1
fi
sql=$(openssl rand -hex 24)
jwt=$(openssl rand -hex 64)
android=$(openssl rand -hex 32)
while IFS= read -r line; do
  case "$line" in
    SQL_PASS=) printf 'SQL_PASS=%s\n' "$sql" ;;
    JWT_SECRET=) printf 'JWT_SECRET=%s\n' "$jwt" ;;
    GO_ANDROID_HASH_SECRET=) printf 'GO_ANDROID_HASH_SECRET=%s\n' "$android" ;;
    *) printf '%s\n' "$line" ;;
  esac
done < .env.example > .env
echo "Created deploy/.env for local use"
