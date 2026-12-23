# Plan 001 — Software Factory MVP

Branch: `001-factory-mvp` (to be created)
Spec: `specs/001-factory-mvp/spec.md`
Brainstorm: `specs/001-factory-mvp/brainstorm.md`

## Stack (Chosen)

- **Frontend**: Vite 8 + React 19 + TS + PF6 (react-core 6.7, react-table 6.7, react-topology 5.x, react-icons). Reasons: PF6 is OpenShift console's design system; Topology gives DAG out-of-box; enmaas-patternfly proves Vite+PF6 build + UBI nginx pattern works on ROSA.
- **Backend API**: Go 1.23, `net/http` + `chi`, embeds `schemas/*.schema.json` (go:embed), validation via `santhosh-tekuri/jsonschema` (draft 2020-12) + custom SPEC invariants. Reasons: K8s-native libs, shares Go types with operator, single binary for validation.
- **Operator**: Go 1.23, `controller-runtime` 0.19 + `kubebuilder` layout, `operator-sdk` optional. Single `Factory` CRD v1alpha1. Reasons: De facto for CRDs, works with ROSA, RBAC minimal.
- **Deploy**: Kustomize base + `deploy.sh <NS>` (same as enmaas-patternfly), UBI9 nginx-126 + UBI9 go-toolset builders, Route Edge TLS, NetworkPolicy, OAuth proxy sidecar optional phase 3.
- **Validation lib (frontend)**: `ajv@8` + `ajv-formats` + `js-yaml` + embedded schemas via `?raw` imports.

Alternatives considered: Python operator (Kopf) — rejected (extra runtime, less K8s idiomatic); single binary UI+API+operator — rejected (separation aids RBAC); CRD per component — deferred (single Factory CR simpler).

## Architecture (MVP)

```
┌─────────────────────────────────────────────┐
│ Browser → Route → Service ui:8080           │
│   Deployment ui (nginx)                     │
│     /         → dist/ SPA (PF6)             │
│     /api/*    → Service api:8080            │
│     headers: CSP/HSTS/etc, clear identity   │
├─────────────────────────────────────────────┤
│ Deployment api (Go)                         │
│   POST /api/v1/validate → ajv+invariants+graph │
│   CRUD /api/v1/factories → K8s API (SA token) │
├─────────────────────────────────────────────┤
│ Deployment operator (Go controller-runtime)  │
│   Reconcile Factory → validate → status.patch│
│   status.conditions [Valid, Ready] + graph   │
├─────────────────────────────────────────────┤
│ CRD factories.factory.openfactory.dev v1alpha1 │
│   spec: {displayName, source.inline.files, factorySpec} │
│   status: {conditions, phase, hash, components, graph, errors} │
└─────────────────────────────────────────────┘
```

Data flow: Upload files → client AJV check → preview graph (client dagre layout) → POST files → API validates → create Factory CR (spec.source.inline.files) → Operator re-validates → status → UI polls `GET /factories/:name` (5s) → renders server graph.

## Work Breakdown

### Phase 0 — Init (done in this scaffold)
- [x] Brainstorm, spec, plan docs
- [x] Repo layout, README, .gitignore, package.json, vite.config.ts, tsconfigs, index.html
- [x] Frontend AppShell (PF Page, nav, theme toggle), placeholder pages, router, lib/factory types + graph derivation
- [x] CRD YAML (`api/config/crd/bases/factory.yaml`), RBAC, Kustomize base stubs
- [x] Backend stubs (`cmd/api`, `cmd/operator`, `internal/controller`, `internal/validation`, `internal/graph`)
- [x] Deploy stubs (`deploy/base/*.yaml`, `deploy/deploy.sh`, Containerfiles)
- [ ] Wire schemas embedding (download `schemas/` from open-factory-spec)

### Phase 1 — Frontend MVP (Pipelines look)
1. **AppShell + nav** — PF Page with dark sidebar, masthead (RH logo + Software Factory), utility header, theme toggle. Routes: `/`, `/factories`, `/factories/:name`, `/factories/:name/:tab`, `/factories/import`, `/activity`. Use enmaas-patternfly `AppShell.tsx` + `lib/theme.tsx` as template.
2. **Factory List** — Table with mock data → then `useFactories()` hook hitting `GET /api/v1/factories` (mirage/mock fallback). Add Import button → `ImportModal`.
3. **Import Modal** — Tabs: Upload (dropzone + `js-yaml`), Paste (factory.yaml + file map), Git (disabled). File parsing: `parseFactoryTree(files: Record<string,string>) → {factoryYaml, workers, runners, etc}`. Client validation: `validateFactoryTree()` using AJV + `spec-invariants.ts` (foreman, runner refs, blueprint). Preview: `deriveGraph(blueprint)` → `FactoryGraph` component.
4. **Factory Detail** — Header + 4 cards (Details/Status/Components/Activity) → tab nav (Overview/Blueprint/Workers/Runners/Automations/Webhooks/YAML). Each card pulls from `useFactory(name)` (poll 5s). Status card shows Conditions table.
5. **Blueprint Graph** — `BlueprintGraph.tsx`: dagre layout, nodes (start/stages/end/gates), edges with `when` labels + tooltips, click → `StageDrawer.tsx`. Falls back to "No blueprint" empty state. Uses `react-topology` or custom SVG (custom chosen for smaller bundle; topology is heavy).
6. **Workers/Runners/etc tabs** — Reusable `ResourceTable` + `DrawerDetail`. Worker drawer renders Markdown body via `react-markdown`.
7. **YAML tab** — Monaco (`@monaco-editor/react`) with file tabs, validation squiggles (from `validationErrors`), Copy/Download zip (`jszip`).
8. **Validation lib** — `lib/factory/validate.ts` (AJV + schemas), `lib/factory/invariants.ts` (SPEC §5), `lib/factory/graph.ts` (DAG derivation).

### Phase 2 — Backend API + Operator
1. **API server** (`cmd/api/main.go`): chi router, handlers for `/health`, `/validate`, CRUD `/factories` (uses `k8s.io/client-go` with in-cluster or kubeconfig). Validation package re-used in `internal/validation` (same schemas + invariants + graph). Graph package `internal/graph` mirrors frontend dag.
2. **Operator** (`cmd/operator/main.go` + `internal/controller/factory_controller.go`): Setup manager, reconcile loop, status patch. Share `internal/validation` + `internal/graph`.
3. **CRD** (`api/config/crd/bases/factory.yaml`): openAPIV3Schema with `x-kubernetes-preserve-unknown-fields` for `factorySpec`. Add `+kubebuilder:printcolumn` for phase, age. Generate `zz_generated.deepcopy.go` via `make generate`.
4. **RBAC** (`deploy/base/rbac/*.yaml`): ClusterRoles for operator (CRD) and api (factories get/list/watch/create/update/delete).
5. **Schemas**: `make fetch-schemas` downloads `schemas/*.json` from `warpdotdev/open-factory-spec@main/schemas`.

### Phase 3 — Deploy to OCP
1. **Containerfiles**: `Containerfile` (UI: node build → nginx), `Containerfile.api` (go build → UBI micro), `Containerfile.operator` (go build → UBI micro). Pin digests, run as 1001.
2. **Kustomize**: `deploy/base/{namespace,crd,rbac,deployment-ui,deployment-api,deployment-operator,service,route,networkpolicy,configmap-nginx}.yaml` + `kustomization.yaml`. `deploy/deploy.sh` mirrors enmaas-patternfly: validates CA, applies base, derives Route host from ingress domain, waits for admission, prints URL.
3. **Headers**: nginx template (`deploy/base/configmap-nginx.yaml`) with CSP/HSTS etc, same as enmaas-patternfly.
4. **Smoke test**: `deploy/smoke.sh` curls `/api/v1/health` + `/` + checks headers.

## File Map (Scaffold)

```
.
├── specs/001-factory-mvp/{brainstorm,spec,plan}.md
├── api/
│   ├── config/crd/bases/factory.yaml (CRD)
│   └── types/factory_types.go (Go type)
├── cmd/
│   ├── api/main.go
│   └── operator/main.go
├── internal/
│   ├── validation/{validate.go, invariants.go}
│   ├── graph/{graph.go}
│   └── controller/factory_controller.go
├── src/
│   ├── main.tsx, App.tsx, index.css, vite-env.d.ts
│   ├── assets/red-hat-logo.svg, factory-logo.svg
│   ├── components/{AppShell, FactoryGraph, StageDrawer, ImportModal, ResourceTable, Cards/*}
│   ├── lib/{theme, gateway, factory/*}
│   └── pages/{FactoriesPage, FactoryDetailPage, ImportPage, OverviewPage}
├── deploy/
│   ├── base/{kustomization.yaml, namespace.yaml, crd.yaml, rbac/, deployment-*.yaml, service.yaml, route.yaml, networkpolicy.yaml, configmap*.yaml}
│   ├── deploy.sh, lib.sh, README.md
│   └── Containerfiles (root)
├── schemas/ (fetched)
├── Makefile, .gitignore, package.json, vite.config.ts, tsconfig.json, index.html
```

## Risks & Mitigations

- **Topology bundle bloat** → start with custom SVG DAG (dagre) < 50KB, add topology later if needed.
- **CRD size** → inline files limited to <500KB; larger → ConfigMapRef (stub).
- **Validation drift** → single schema source (fetch-schemas), shared invariants tested via Go+TS cross-tests (same fixtures).
- **RBAC** → namespace-scoped Factories, no cluster read; operator SA narrow.

## Next Steps (Tasks)

1. Scaffold repo (this plan) → `npm ci && npm run build` smoke.
2. Implement Import + List + Detail shell with mock data.
3. Wire AJV validation + graph derivation + Blueprint DAG.
4. Implement Go API `/validate` + K8s CRUD stub, integrate frontend.
5. Write CRD + operator reconcile, `make manifests` + local kind test.
6. Write Containerfiles + Kustomize + deploy.sh, deploy to emerg `software-factory` ns, verify Route + headers.

## Open Questions → Decisions

- Monaco vs CodeMirror: Monaco (familiar, but 500KB). Start with Monaco lite.
- Zip handling: `jszip` client-side for YAML tab download.
- Factory CR name validation: DNS-1123, sync with `factory.yaml:name` field (warn if mismatch, use CR name canonical).
