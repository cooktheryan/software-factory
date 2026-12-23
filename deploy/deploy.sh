#!/usr/bin/env bash
# Fail closed: with set -euo pipefail (below), any oc lookup failure aborts
# before the egress policies are rendered.
set -euo pipefail
NS="${1:-software-factory}"
SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
BASE="$SCRIPT_DIR/base"

# Namespace must match the base manifests, which pin
# metadata.namespace: software-factory (parameterized overlays are
# post-MVP per specs/001-factory-mvp).
if [[ "$NS" != "software-factory" ]]; then
  echo "ERROR: this base is pinned to the 'software-factory' namespace (got '$NS'); parameterized overlays are post-MVP" >&2
  exit 1
fi

# CRDs live with the Go API (api/config/crd/bases); sync them into the
# kustomize base so it stays self-contained (kustomize load-restrictor).
CRD_SRC="$SCRIPT_DIR/../api/config/crd/bases"
if ! compgen -G "$CRD_SRC/*.yaml" >/dev/null; then
  echo "ERROR: no CRD manifests found in $CRD_SRC" >&2
  exit 1
fi
mkdir -p "$BASE/crd"
rm -f "$BASE"/crd/*.yaml
cp "$CRD_SRC/"*.yaml "$BASE/crd/"

echo "Deploying software-factory to namespace $NS ..."
oc apply -f "$BASE/namespace.yaml" --dry-run=client -o yaml | oc apply -f -
oc project "$NS" >/dev/null 2>&1 || true

# Egress to the Kubernetes API and cluster DNS: OVN-Kubernetes applies
# egress policy to DNAT'd destinations (service VIPs), which no
# namespaceSelector can match. Derive the kubernetes service VIP, DNS
# service VIP, service network, and API endpoint IPs from the cluster and
# fail fast if any can't be resolved. Applied BEFORE the kustomize so pods
# never run with egress isolation but no API/DNS allow rules.
K8S_VIP=$(oc get svc kubernetes -n default -o jsonpath='{.spec.clusterIP}') || { echo "ERROR: could not get kubernetes service VIP" >&2; exit 1; }
DNS_VIP=$(oc get svc dns-default -n openshift-dns -o jsonpath='{.spec.clusterIP}') || { echo "ERROR: could not get cluster DNS service VIP" >&2; exit 1; }
SERVICE_NET=$(oc get network.config.openshift.io cluster -o jsonpath='{.spec.serviceNetwork[0]}') || { echo "ERROR: could not get cluster service network (OpenShift required)" >&2; exit 1; }
if [[ ! "$K8S_VIP" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || [[ ! "$DNS_VIP" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]] || [[ ! "$SERVICE_NET" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+/[0-9]+$ ]]; then
  echo "ERROR: could not resolve cluster networks (VIP='$K8S_VIP' DNS='$DNS_VIP' serviceNetwork='$SERVICE_NET')" >&2
  exit 1
fi
ENDPOINTS=$(oc get endpoints kubernetes -n default -o jsonpath='{.subsets[*].addresses[*].ip}') || { echo "ERROR: could not get Kubernetes API endpoints" >&2; exit 1; }
API_IPS=$(printf '%s\n' "$ENDPOINTS" | tr -s '[:space:]' '\n' | sort -u)
if [[ -z "$API_IPS" ]]; then
  echo "ERROR: could not resolve Kubernetes API endpoints" >&2
  exit 1
fi
API_BLOCKS=""
for ip in $API_IPS; do
  if [[ ! "$ip" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
    echo "ERROR: non-IPv4 Kubernetes API endpoint '$ip' — refusing to render policy" >&2
    exit 1
  fi
  API_BLOCKS+="        - ipBlock: { cidr: ${ip}/32 }"$'\n'
done

# Apply the base policy and the generated egress-api policy in ONE apply so
# pods are never isolated without the full rule set (base policy carries DNS
# egress; egress-api carries the DNAT-safe API entries), before the
# kustomize creates any workloads.
cat "$BASE/networkpolicy.yaml" - <<EOF | oc apply -f -
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: software-factory-egress-api
  namespace: $NS
spec:
  podSelector: {}
  policyTypes: [Egress]
  egress:
    - to:
        - ipBlock: { cidr: ${K8S_VIP}/32 }
        - ipBlock: { cidr: $SERVICE_NET }
${API_BLOCKS}      ports: [{ port: 6443 }, { port: 443 }]
    - to:
        - ipBlock: { cidr: ${DNS_VIP}/32 }
      ports: [{ port: 53, protocol: UDP }, { port: 53, protocol: TCP }]
EOF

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
