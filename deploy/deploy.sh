#!/usr/bin/env bash
set -euo pipefail
NS="${1:-software-factory}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
BASE="$SCRIPT_DIR/base"

echo "Deploying software-factory to namespace $NS ..."
oc apply -f "$BASE/namespace.yaml" --dry-run=client -o yaml | oc apply -f -
oc project "$NS" >/dev/null 2>&1 || true
oc apply -k "$BASE"

# Wait for CRD
echo "Waiting for CRD ..."
oc wait --for=condition=Established crd/factories.factory.openfactory.dev --timeout=60s || true

# Wait for deployments
for dep in software-factory-operator software-factory-api software-factory-ui; do
  echo "Waiting for $dep ..."
  oc rollout status deploy/"$dep" -n "$NS" --timeout=120s || true
done

HOST=$(oc get route software-factory -n "$NS" -o jsonpath='{.spec.host}' 2>/dev/null || echo "")
if [[ -n "$HOST" ]]; then
  echo "Route: https://$HOST"
else
  echo "No route yet — check oc get route -n $NS"
fi
