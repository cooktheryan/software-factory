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

## Using the Software Factory

Once deployed, open the Route URL printed by `deploy/deploy.sh` (or `oc get route software-factory -n software-factory -o jsonpath='{.spec.host}'`). The UI is an OpenShift-console-style SPA with a dark sidebar: **Workloads → Factories** is the main entry point.

### 1. Import a factory

1. Click **Factories** in the sidebar, then **Import Factory** (also on the empty state).
2. Choose a mode:
   - **Upload** — drag-and-drop `factory.yaml` plus any companion files (`workers/<name>/worker.md`, `runners/<name>.yaml`, `stages/<name>.md`, `automations/<name>/automation.md`, `webhooks/<name>.yaml`). A zip of the tree works too.
   - **Paste** — paste `factory.yaml` into the editor and add companion files to the file map.
   - **Git** — URL + ref + path (coming soon, disabled).
3. The client validates every file against the Open Factory Spec JSON Schemas (AJV) plus SPEC §5 invariants: exactly one `foreman` worker, runner references resolve, the blueprint is acyclic with all stages reachable, and `workerDefaults`/`agentDefaults`/`extends` are mutually exclusive.
4. Review the **preview**: the Blueprint DAG (nodes, conditional edges, gate diamonds) plus component counts and any validation errors.
5. **Create** posts the tree to the API, which re-validates server-side and writes a `Factory` CR. You land on the factory's detail page.

A ready-made example lives in [`examples/triage-prioritize/`](examples/triage-prioritize/) — upload those files to get a triage → prioritize → implement → handoff factory with one human gate.

### 2. Browse factories

- **Factory list** — name, display name, phase label (Ready/Pending/Failed), worker/runner/stage counts, age. Search by name, filter by phase, paginate, or bulk-delete.
- **Overview tab** — Details (API address, Factory ID, source), Status conditions (Valid/Ready with reasons), Components inventory, and an Activity placeholder (runs are post-MVP).
- **Blueprint tab** — the stage DAG. Solid edges are unconditional; dashed edges carry a `when` condition (hover for the tooltip). Gate diamonds mark stages with human approval (`prompt` + `outputs`). Click any stage to open the drawer: worker, prompt (inline or `file:` reference), inputs/outputs, gates, and outgoing edges. **View YAML** toggles the raw blueprint subtree.
- **Workers / Runners / Automations / Webhooks tabs** — tables with click-through drawers. Workers render their Markdown body; runners show platform badges (linux/mac/windows) and `instanceShape`; webhooks show `authMode`.
- **YAML tab** — Monaco editor over the reconstructed file tree, one tab per file. Toggle **Edit**, make changes, **Save** patches the Factory CR and re-validates. Copy-all and download-zip are available.

### 3. Verify from the cluster

```sh
oc get factories -n software-factory               # phase should be Ready
oc get factory <name> -o jsonpath='{.status.conditions}' -n software-factory
oc get factory <name> -o jsonpath='{.status.blueprintGraph}' -n software-factory
```

### 4. What the operator does

The operator watches `Factory` CRs, parses `spec.source.inline.files`, validates the tree against the embedded schemas, derives `status.blueprintGraph` (nodes + edges + gate overlays), and writes `status.conditions` (`Valid`, `Ready`). Invalid factories stay readable in the UI but show `Valid=False` with the offending paths.

### API

Same-origin under `/api` (no K8s token in the browser):

```
GET    /api/v1/health
GET    /api/v1/factories
POST   /api/v1/factories          {name, displayName?, files}
GET    /api/v1/factories/:name
PUT    /api/v1/factories/:name    {files}
DELETE /api/v1/factories/:name
POST   /api/v1/validate           {files}
GET    /api/v1/factories/:name/graph
GET    /api/v1/factories/:name/yaml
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
