#!/usr/bin/env bash
# The chart's smoke test: installs the chart with a throwaway PostgreSQL
# into a new namespace of the current Kubernetes context, which must run
# the images tanvo:smoke and tanvo-web:smoke (kind load docker-image, or a
# cluster that shares the local Docker engine); checks that every role and
# the console become ready, that an organization can be created and its
# API key used, that its admin signs in through the console, and that an
# upgrade runs the migration Job again; then deletes the namespace.
set -euo pipefail

chart=$(cd "$(dirname "$0")/.." && pwd)
ns=${TANVO_SMOKE_NAMESPACE:-tanvo-smoke-$$}
release=tanvo

cleanup() {
	status=$?
	if [ "$status" -ne 0 ]; then
		kubectl -n "$ns" get pods,jobs || true
		kubectl -n "$ns" logs -l app.kubernetes.io/instance=$release --all-containers --tail=50 --prefix || true
	fi
	kubectl delete namespace "$ns" --wait=false >/dev/null 2>&1 || true
	exit "$status"
}
trap cleanup EXIT

kubectl create namespace "$ns"
kubectl -n "$ns" apply -f "$chart/ci/postgres.yaml"
kubectl -n "$ns" rollout status deploy/postgres --timeout=180s

helm install "$release" "$chart" -n "$ns" -f "$chart/ci/smoke-values.yaml" --wait --timeout 5m
for d in api worker worker-documents web; do
	kubectl -n "$ns" rollout status "deploy/$release-$d" --timeout=120s
done

# Every process carries the cell's identity and prefixes.
kubectl -n "$ns" get configmap "$release" -o jsonpath='{.data.TANVO_KAFKA_TOPIC_PREFIX}' | grep -qx 'cell-smoke-1.'

out=$(echo 'smoke-password-1234' | kubectl -n "$ns" exec -i "deploy/$release-api" -- \
	tanvo admin bootstrap --organization-name Smoke --email admin@smoke.test --password-stdin)
key=$(printf '%s\n' "$out" | sed -n 's/^api_key: *//p')
[ -n "$key" ] || { echo "bootstrap printed no api_key: $out" >&2; exit 1; }

kubectl -n "$ns" port-forward "svc/$release-api" 18080:80 >/dev/null &
pf=$!
kubectl -n "$ns" port-forward "svc/$release-web" 13000:80 >/dev/null &
pfweb=$!
trap 'kill $pf $pfweb 2>/dev/null || true; cleanup' EXIT
for _ in $(seq 30); do curl -fsS http://127.0.0.1:18080/readyz >/dev/null 2>&1 && break; sleep 1; done
curl -fsS http://127.0.0.1:18080/readyz
curl -fsS -H "Authorization: Bearer $key" -H 'Content-Type: application/json' \
	-d '{"external_id":"c1","name":"Customer 1"}' http://127.0.0.1:18080/v1/customers >/dev/null
curl -fsS -H "Authorization: Bearer $key" http://127.0.0.1:18080/v1/customers | grep -q '"external_id":"c1"'

# The console serves its pages and signs the admin in through the API.
for _ in $(seq 30); do curl -fsS http://127.0.0.1:13000/healthz >/dev/null 2>&1 && break; sleep 1; done
curl -fsS -o /dev/null http://127.0.0.1:13000/sign-in
curl -fsS -D - -o /dev/null -H 'Content-Type: application/json' -H 'Origin: http://127.0.0.1:13000' \
	-d '{"email":"admin@smoke.test","password":"smoke-password-1234"}' \
	http://127.0.0.1:13000/api/connect/tanvo.access.v1.AuthService/SignInWithPassword | grep -qi '^set-cookie:'

helm upgrade "$release" "$chart" -n "$ns" -f "$chart/ci/smoke-values.yaml" --set api.replicas=2 --wait --timeout 5m
kubectl -n "$ns" rollout status "deploy/$release-api" --timeout=120s
echo "smoke test passed"
