# Software Factory

Kubernetes-native Software Factory UI and Operator for the **[Open Factory Spec v0.2.0](https://github.com/warpdotdev/open-factory-spec)** — a declarative, version-controlled definition for multi-agent software factories (`factory.yaml` + `workers/` + `runners/` + `automations/` + `blueprints` + `webhooks`).

Looks and behaves like **OpenShift Pipelines / Tekton**: a PatternFly 6 DAG visualizer for Blueprint stages (transitions + human gates), with a single `Factory` CRD backing the factory, and a Go operator validating the tree against the spec's JSON Schemas.

> **Cluster**: `api.emerg.pcbk.p1.openshiftapps.com:6443` (ROSA 4.21, `software-factory` namespace)
> **Spec**: `specs/001-factory-mvp/spec.md` · **Plan**: `specs/001-factory-mvp/plan.md` · **Brainstorm**: `specs/001-factory-mvp/brainstorm.md`

## Stack

- **Frontend**: Vite 8 + React 19 + TypeScript + PatternFly 6 (`@patternfly/react-core@6.7`, `react-table`, `react-charts`, `react-topology`), `react-router`
- **API**: Go (`cmd/api`) — `/api/v1/validate` + Factory CRUD proxy, embeds `schemas/` from open-factory-spec
- **Operator**: Go (`cmd/operator`) — `controller-runtime`, single `Factory` CRD (`factory.openfactory.dev/v1alpha1`), validates and derives `status.blueprintGraph`
- **Deploy**: UBI9 nginx (SPA + `/api` reverse proxy), OpenShift Route (Edge TLS), OAuth proxy sidecar, Kustomize, NetworkPolicy, non-root 1001 / restricted-v2

## Quick Start

```sh
# frontend dev (proxies /api to local Go API or kube port-forward)
npm ci
npm run dev          # http://127.0.0.1:5173

# run Go API locally (needs kubeconfig)
go run ./cmd/api --kubeconfig ~/.kube/config

# run operator locally
go run ./cmd/operator --kubeconfig ~/.kube/config

# build images
podman build -f Containerfile -t quay.io/rcook/software-factory:dev .
podman build -f Containerfile.api -t quay.io/rcook/software-factory-api:dev .

# deploy to OpenShift (creates namespace, CRD, operator, api, ui, route)
deploy/deploy.sh software-factory
```

## Factory Upload

UI **Import Factory** supports:

- **ConfigMap / inline YAML** — paste or upload `factory.yaml` + companion files (`workers/*/worker.md`, `runners/*.yaml`, `stages/*.md`, `automations/*/automation.md`, `webhooks/*.yaml`). Client validates against `schemas/` schemas, renders Blueprint DAG preview, then creates `Factory` CR.
- **Git URL** — `https://github.com/<owner>/<repo>@<ref>/path/to/factory` (phase 2)
- **Round-trip** — `GET /api/v1/factories/:name/yaml` reconstructs the tree.

## Architecture

```
┌──────────── OpenShift (namespace software-factory) ─────────────┐
│ Route (Edge) → Service (ui:8080) → Deployment (ui + oauth-proxy) │
│                      │                                           │
│               nginx  /api/*  ──→  Service api:8080 ──→ K8s API    │
│               static SPA  ←──────────────────────────────┘        │
│                                                                 │
│ Deployment operator → watches factories.factory.openfactory.dev   │
│                     validates + fills status.{conditions,graph}  │
│                                                                 │
│ CRD: Factory (v1alpha1) — spec.factorySpec + status.blueprintGraph│
│ PVC: factory-artifacts (on demand)                               │
└──────────────────────────────────────────────────────────────────┘
```

## Docs

- `specs/001-factory-mvp/brainstorm.md` — full brainstorm (Pipelines UX, CRD design, phased plan)
- `specs/001-factory-mvp/spec.md` — functional spec (MVP)
- `specs/001-factory-mvp/plan.md` — implementation plan + tasks
- `docs/factory-crd.md` — CRD field reference
- `deploy/README.md` — deployment details

## Security

- CSP/HSTS/X-Frame/X-Content-Type/Referrer/Permissions headers in nginx
- Identity headers stripped before proxy, XFF normalized
- NetworkPolicy: ingress from openshift-ingress + same namespace, egress to kube-apiserver + DNS + optional Git
- Images run as 1001, readOnlyRootFilesystem, drop ALL, no SA token in UI pod
- `ocr` gate before every commit/push

## License

MIT — spec is MIT.
