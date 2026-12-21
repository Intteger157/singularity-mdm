#!/usr/bin/env bash
# First installation on a single Docker host.
set -euo pipefail
cd "$(dirname "$0")"
umask 077
die() { echo "$*" >&2; exit 1; }
[[ $# -le 1 ]] || die 'Usage: bash install.sh [https://mdm.example.com]'
url=${1:-http://localhost:8080}
[[ "$url" == http://localhost:8080 || "$url" =~ ^https://[a-zA-Z0-9][a-zA-Z0-9.-]*(:[0-9]{1,5})?$ ]] ||
  die 'Use an HTTPS origin without a trailing slash, or omit it for local testing.'
docker info >/dev/null
docker compose version >/dev/null
if [[ ! -f .env ]]; then
  [[ ! -d volumes/db ]] || die 'Restore the original .env before starting an existing database.'
  bash init-env.sh "$url"
fi
for field in PUBLIC_BASE_URL GO_ANDROID_BASE_URL; do
  grep -Fxq "$field=$url" .env || die "Use the same address as $field in deploy/.env."
done
export GO_ANDROID_BASE_URL="$url" PUBLIC_BASE_URL="$url" PUBLIC_PROTOCOL="${url%%:*}"
mkdir .install-lock 2>/dev/null || die 'Another installation is running. Check deploy/.install-lock.'
trap 'rmdir .install-lock' EXIT
# Create host-owned parents before Docker initializes its bind mounts.
mkdir -p volumes/files
docker compose build
docker compose up -d --wait postgresql
sql() {
  docker compose exec -T postgresql sh -ec 'exec psql -X -v ON_ERROR_STOP=1 -U "$POSTGRES_USER" -d "$POSTGRES_DB" "$@"' sh "$@"
}
needs_bootstrap=$(sql -Atc "SELECT to_regclass('public.users') IS NULL")
if [[ "$needs_bootstrap" == t ]]; then
  if [[ -z ${HMDM_BOOTSTRAP_ADMIN_PASSWORD:-} ]]; then
    read -rsp 'Choose the admin password (12–128 bytes): ' HMDM_BOOTSTRAP_ADMIN_PASSWORD
    echo
  fi
  bytes=$(printf %s "$HMDM_BOOTSTRAP_ADMIN_PASSWORD" | wc -c)
  (( bytes >= 12 && bytes <= 128 )) || die 'Invalid password length.'
  export HMDM_BOOTSTRAP_ADMIN_PASSWORD
  docker compose run --rm --no-deps -T -e HMDM_BOOTSTRAP_ADMIN_PASSWORD server-windows db-bootstrap
else
  docker compose run --rm --no-deps -T server-windows db-check
fi
unset HMDM_BOOTSTRAP_ADMIN_PASSWORD

# Only initialize the empty default configuration. Preserve existing assignments.
needs_launcher=$(sql -Atc "SELECT EXISTS (SELECT 1 FROM configurations WHERE id=1 AND customerid=1 AND mainappid IS NULL AND COALESCE(launcherurl,'')='') AND NOT EXISTS (SELECT 1 FROM applications WHERE pkg='com.hmdm.launcher')")
if [[ "$needs_launcher" == t ]]; then
  [[ ! -e volumes/files/singularity-android ]] || [[ -s volumes/android-private/launcher.p12 ]] ||
    die 'Restore the original Android signing key before continuing.'
  mkdir -p volumes/android-build/out volumes/android-private
  job() {
    docker compose -f compose.yaml -f compose.android.yaml run --rm --no-deps -T \
      --user "$(id -u):$(id -g)" "$1"
  }
  job android-build
  job android-sign
  read -r code version < volumes/android-private/version
  apk=volumes/android-private/launcher.apk
  digest=$(openssl dgst -sha256 -binary "$apk" | openssl base64 -A | tr '+/' '-_')
  path="singularity-android/launcher-$code.apk"
  mkdir -p volumes/files/singularity-android
  cp "$apk" "volumes/files/$path.tmp"
  chmod 644 "volumes/files/$path.tmp"
  mv "volumes/files/$path.tmp" "volumes/files/$path"
  sql -v "url=$url/files/$path" -v "digest=$digest" -v "version=$version" -v "code=$code" < android/register.sql
  echo "Android launcher ready at $url/files/$path"
else
  echo 'Keeping existing Android catalog and configuration.'
fi
docker compose up -d --wait
echo "Open $url and sign in as admin."
