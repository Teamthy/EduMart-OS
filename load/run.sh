#!/usr/bin/env bash
# Builds a filled database next to the local one, starts an API on it and runs the spike.
set -euo pipefail
cd "$(dirname "$0")/.."
psql() { docker exec -i edumart-db-1 psql -q -U postgres -v ON_ERROR_STOP=1 "$@"; }
work=$(mktemp -d)
export EDUMART_ENV=development EDUMART_HTTP_ADDR=:8090 RATE_LIMIT_PER_MINUTE=1000000
export DATABASE_URL='postgres://edumart_api:local_api_password@localhost:5432/edumart_load?sslmode=disable'
export REDIS_URL=redis://localhost:6379/1
export AUTH_JWT_SECRET=local-only-jwt-secret-at-least-32-characters AUTH_ISSUER=http://localhost:9999

(cd api && go build -o "$work/" ./cmd/api ./cmd/migrate ./cmd/seed)
if [ -n "${FRESH:-}" ]; then psql -c 'DROP DATABASE IF EXISTS edumart_load'; fi
if ! psql -tc "SELECT 1 FROM pg_database WHERE datname = 'edumart_load'" | grep -q 1; then
  psql -c 'CREATE DATABASE edumart_load OWNER edumart_api'
  "$work/migrate" && "$work/seed"
  psql -d edumart_load < load/fill.sql
else
  "$work/migrate"
fi

"$work/api" > "$work/api.log" 2>&1 &
api=$!
trap 'kill $api; echo "API log: $work/api.log"' EXIT
for _ in $(seq 50); do curl -sf localhost:8090/readyz > /dev/null && break; sleep 0.2; done
k6 run ${K6_ARGS:-} load/exam-spike.js
