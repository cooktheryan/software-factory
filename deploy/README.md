# Deploy

```
deploy/deploy.sh software-factory
```

Applies `deploy/base/` via Kustomize: Namespace, CRD, RBAC, Deployments (ui/api/operator), Services, Route, NetworkPolicy, nginx ConfigMap.

Like `enmaas-patternfly/deploy/deploy.sh`:
- Derives Route host from ingress domain if no Route exists
- Validates headers (CSP/HSTS)
- Pins images by digest for prod

## Local

```
npm ci && npm run dev   # frontend on 5173, proxies /api to localhost:8081
go run ./cmd/api --addr :8081 --kubeconfig ~/.kube/config
go run ./cmd/operator --kubeconfig ~/.kube/config
```

## Images

```
podman build -f Containerfile -t quay.io/rcook/software-factory:latest .
podman build -f Containerfile.api -t quay.io/rcook/software-factory-api:latest .
podman push quay.io/rcook/software-factory:latest
```
