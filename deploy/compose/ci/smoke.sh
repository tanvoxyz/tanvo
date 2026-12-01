#!/usr/bin/env bash
# The Compose files' smoke test, on the local Docker engine: runs
# compose.yaml with compose.events.yaml under a throwaway project, builds
# the images from this repository unless TANVO_IMAGE and TANVO_WEB_IMAGE
# name local ones, and checks that every service becomes healthy, that an
# organization can be created and its API key used, that its admin signs in
# through the console, and that an event reaches ClickHouse through
# Redpanda; then removes the project and its volumes.
set -euo pipefail

dir=$(cd "$(dirname "$0")/.." && pwd)
project=tanvo-smoke-$$
envfile=$(mktemp)
api=127.0.0.1:${TANVO_SMOKE_API_PORT:-18380}
web=127.0.0.1:${TANVO_SMOKE_WEB_PORT:-13380}
clickhouse_password=$(openssl rand -hex 16)

cat >"$envfile" <<ENV
COMPOSE_FILE=compose.yaml:compose.events.yaml
COMPOSE_PROJECT_NAME=$project
TANVO_IMAGE=${TANVO_IMAGE:-tanvo-smoke}
TANVO_WEB_IMAGE=${TANVO_WEB_IMAGE:-tanvo-web-smoke}
TANVO_VERSION=${TANVO_VERSION:-smoke}
TANVO_PULL_POLICY=${TANVO_PULL_POLICY:-missing}
TANVO_SECRET_KEY=$(openssl rand -base64 32)
POSTGRES_PASSWORD=$(openssl rand -hex 16)
CLICKHOUSE_PASSWORD=$clickhouse_password
TANVO_API_BIND=$api
TANVO_WEB_BIND=$web
ENV

compose() { docker compose --project-directory "$dir" --env-file "$envfile" "$@"; }

cleanup() {
	status=$?
	if [ "$status" -ne 0 ]; then
		compose ps -a || true
		compose logs --tail=50 || true
	fi
	compose down -v --remove-orphans >/dev/null 2>&1 || true
	rm -f "$envfile"
	exit "$status"
}
trap cleanup EXIT

compose up -d --wait --wait-timeout 900

out=$(echo 'smoke-password-1234' | compose exec -T tanvo \
	tanvo admin bootstrap --organization-name Smoke --email admin@smoke.test --password-stdin)
key=$(printf '%s\n' "$out" | sed -n 's/^api_key: *//p')
[ -n "$key" ] || { echo "bootstrap printed no api_key: $out" >&2; exit 1; }

curl -fsS -H "Authorization: Bearer $key" -H 'Content-Type: application/json' \
	-d '{"external_id":"c1","name":"Customer 1"}' "http://$api/v1/customers" >/dev/null
curl -fsS -H "Authorization: Bearer $key" "http://$api/v1/customers" | grep -q '"external_id":"c1"'

# The console serves its pages and signs the admin in through the API.
curl -fsS -o /dev/null "http://$web/sign-in"
curl -fsS -D - -o /dev/null -H 'Content-Type: application/json' -H "Origin: http://$web" \
	-d '{"email":"admin@smoke.test","password":"smoke-password-1234"}' \
	"http://$web/api/connect/tanvo.access.v1.AuthService/SignInWithPassword" | grep -qi '^set-cookie:'

# An event goes through Redpanda to ClickHouse.
curl -fsS -o /dev/null -H "Authorization: Bearer $key" -H 'Content-Type: application/json' \
	-d '{"transaction_id":"t1","external_subscription_id":"s1","code":"calls","properties":{"n":"1"}}' \
	"http://$api/v1/events"
n=0
for _ in $(seq 30); do
	n=$(compose exec -T clickhouse clickhouse-client --user tanvo --password "$clickhouse_password" -d tanvo -q 'SELECT count() FROM events_raw')
	[ "$n" -gt 0 ] && break
	sleep 2
done
[ "$n" -gt 0 ] || { echo "no event reached ClickHouse" >&2; exit 1; }

echo "smoke test passed"
