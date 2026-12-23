# Spec 001 — Software Factory MVP (Open Factory Spec Viewer + Pipeline UX)

## Objective

Ship a Kubernetes-native **Software Factory** viewer/ designer that ingests Open Factory Spec `v0.2.0` YAML trees (`factory.yaml` + workers/runners/automations/webhooks/blueprint) and renders them with an **OpenShift Pipelines-like PatternFly experience** on OpenShift (`api.emerg.pcbk.p1.openshiftapps.com`). Backed by a **single `Factory` CRD** and a Go operator that validates against the spec's JSON Schemas.

## Background

- **Spec**: `warpdotdev/open-factory-spec@v0.2.0` — declarative factory: `factory.yaml` (name, repositories, workerDefaults, blueprint, etc), `workers/<name>/worker.md` (frontmatter + prompt body), `runners/<name>.yaml`, `automations/<name>/automation.md`, `webhooks/<name>.yaml`, `stages/<name>.md`, `skills/`, `scorers/`, `benchmarks/`. Full schema set in `schemas/*.schema.json`, invariants in `SPEC.md` §5.
- **Cluster**: ROSA 4.21 (dark console, Pipelines operator 1.24.4 installed, Tekton CRDs present). Namespace `software-factory` only, never touching existing projects. Use `oc` logged in as `cooktheryan`.
- **Reference UI**: OCP Console Overview screenshot (Details/Status/Activity cards, Getting started 3-col, dark sidebar, masthead utilities) + Tekton Pipelines PipelineRun graph (horizontal DAG, gate diamonds, log tabs).
- **Reuse**: `enmaas-patternfly` patterns — Vite+PF6 SPA, UBI nginx reverse proxy, same deploy.sh/Containerfile grammar, oauth-proxy sidecar, NetworkPolicy, CSP headers.

## Goals (MVP)

1. **Import Factory** — upload/paste `factory.yaml` tree (zip or individual files) or ConfigMap ref → client validation (AJV vs schemas) → Blueprint DAG preview → create `Factory` CR → server re-validation in operator → `status.phase=Ready`.
2. **Factory List** — table of Factory CRs (name, displayName, phase, workers/runners/stages counts, age) with search/filter/pagination, bulk delete.
3. **Factory Detail** — Overview cards (Details, Status conditions, Components inventory, Recent Runs placeholder) + tabs: Blueprint (DAG), Workers, Runners, Automations, Webhooks, YAML (Monaco).
4. **Blueprint Visual** — PF Topology or custom SVG DAG: Start → stage nodes → End, edges labeled with `when`, gate diamonds with `prompt/outputs`. Click stage → drawer with worker, prompt/file, inputs/outputs, gates. Handles flat stages MVP; nested scopes collapsed as group node.
5. **Workers/Runners/Automations/Webhooks tables** — list + drawer detail; runner platform badge (linux/mac/windows), automation triggers, webhook authMode.
6. **YAML editor** — Monaco with validation markers; save patches Factory CR; copy/download tree.
7. **Validation** — client (AJV) + server (Go embedding schemas + SPEC §5 invariants: foreman uniqueness, runner refs, blueprint reachability/acyclic, `workerDefaults` mutual exclusion).
8. **OpenShift deploy** — CRD + operator + API + UI + Route (Edge), Kustomize, `deploy.sh <NAMESPACE>`, restricted-v2, non-root 1001.

## Non-Goals (Post-MVP)

- Full runtime execution (FactoryRuns spawning Jobs) — placeholder UI only; status/activity cards show empty state.
- `imports/<alias>.yaml` + shared Warp components + `warp/<name>@<selector>` resolution.
- `scorers/`, `benchmarks/`, `skills/` deep UI (list only).
- Git URL importer (public GitHub) — spec'd, stubbed.
- Multi-cluster, ArgoCD GitOps, cluster-wide Factory.
- OIDC user-per-factory isolation (single namespace).

## Functional Requirements

### FR1 — Navigation & Shell
- PF Page with dark sidebar (PF `Page` + `Nav`): Sections: Core (Overview, Projects, Search), Ecosystem, Workloads → Factories, FactoryRuns, Runners, Administration. Masthead: Red Hat logo (from enmaas-patternfly `assets/red-hat-logo.svg`), "Software Factory" product, utility bar (app launcher, notifications badge, help, user menu). Theme toggle (light/dark) via `ThemeProvider` (same as enmaas-patternfly `lib/theme.tsx`).
- Routes: `/` → `/factories`, `/factories`, `/factories/:name`, `/factories/:name/:tab`, `/factories/import`, `/runners`, `/activity`.

### FR2 — Import Factory
- Entry: "Import Factory" primary button on list + empty state.
- Modes (tabs): **Upload** (drag-drop `factory.yaml` + optional zip of tree), **Paste** (factory.yaml textarea + file map editor), **Git** (URL + ref + path — disabled with coming-soon badge).
- Parsing: frontend uses `js-yaml` to parse uploads into `Map<path, content>`; validates each file against its schema (factory.schema.json, worker.schema.json, runner.schema.json, etc) via AJV 2020-12 + custom `spec-invariants` checks (at least one foreman).
- Preview: Before create, show derived `blueprintGraph` (nodes/edges) + components counts + validation error list (PF AlertGroup).
- Create: `POST /api/v1/factories` {name, displayName?, files} → API validates, creates Factory CR `{spec.source.inline.files, spec.factorySpec}`. On success, navigate to `/factories/:name`. On error, stay with error alert.

### FR3 — Factory List
- Table columns: Name (link), Display Name, Phase (PF Label + icon: Ready=green, Pending=yellow, Failed=red), Workers, Runners, Stages, Age, Actions (Delete). PF Toolbar filters: search name, phase select, pagination (5/10/20).
- Empty state: PF EmptyState with "No factories" + Import button + link to `warp-factory-examples`.
- Data: `GET /api/v1/factories` → `FactoryList` (K8s list watch; API caches 5s). Loading → Spinner; error → Alert + Retry.

### FR4 — Factory Detail (Overview)
- Header: Factory name + displayName, phase badge, Edit YAML + Delete + Import new version actions.
- Cards (mirroring OCP Overview): **Details** (Factory API address = Route host, Factory ID = UID, source type, creationTimestamp), **Status** (conditions: Valid/Ready with reason/message, lastTransitionTime), **Components** (inventory counts with links to tabs), **Activity** (placeholder "No runs yet" + link to Runs).
- Below cards: Blueprint mini-graph (collapsed) + recent validation errors alert if any.

### FR5 — Blueprint Tab (DAG)
- States: No blueprint → EmptyState "This factory has no blueprint; workers run dynamically." + docs link.
- With blueprint: horizontal DAG. Nodes: `start` (circle), stage rects (color: ready=blue, failed=red, gate-pending=orange), `end`. Edges: unconditional solid, conditional dashed + tooltip with `when`. Gates: diamond overlay on stage, badge count. Nested scope: group rect with label, expand/collapse.
- Interaction: Click node → drawer (PF DrawerPanel) showing stage fields: `worker`, `prompt` (inline or `file:` reference with linked content), `inputs`/`outputs`, `gates` (each with `when`/`prompt`/`outputs`), `to` edges. Drawer tabs: Overview, YAML.
- Source toggle: "View YAML" button switches to Monaco JSON schema view of `factory.yaml` `blueprint` subtree with line numbers + validation.

### FR6 — Workers / Runners / Automations / Webhooks Tabs
- Each: PF Table (name, key fields, age) + click → drawer.
  - Workers: name, workerRole badge (foreman/custom), model/harness, runner, spawnableBy count, body excerpt. Detail shows frontmatter + Markdown body rendered (react-markdown).
  - Runners: name, platform (os label), instanceShape/image, computerUse badge, setup commands collapsed.
  - Automations: name, triggers count (provider/event), target (worker or stage), schedule cron if any.
  - Webhooks: name, authMode (token/url-token/signature), secretName.
- Fallback: "No <kind> defined" empty state with example snippet.

### FR7 — YAML Tab
- Monaco editor (read-only by default, Edit toggle) showing reconstructed tree: tabbed by file (`factory.yaml`, `workers/.../worker.md`, `runners/...yaml`, etc). Editor shows validation markers (squiggles) linked to error list. Save patches CR `spec.source.inline.files`. Copy-all / Download zip buttons.

### FR8 — Validation (Client + Server)
- **Client**: AJV with `factory.schema.json` + `worker.schema.json` + `runner.schema.json` + `automation.schema.json` + `webhook.schema.json` + `common.schema.json` (embedded via Vite `?raw`). Additional SPEC §5 checks: exactly one foreman, runner refs exist, `factory.yaml` at least one of `workerDefaults/agentDefaults/extends`, `blueprint` root worker is foreman, stages unique, `to` reachability, `spawnableBy` no blueprint.
- **Server**: Go embeds `schemas/` (go:embed), validates with `github.com/santhosh-tekuri/jsonschema` + custom invariant funcs. Returns `{valid, errors: [{path, message, schemaRef}], graph}`. Operator re-validates on reconcile and writes `status.validationErrors` + `status.conditions`.
- Errors surfaced inline (field-level) + top AlertGroup + `status.conditions[Valid=False]`.

### FR9 — API Contract
```
GET  /api/v1/health → {ok:true, version}
GET  /api/v1/factories → {items: FactorySummary[]}
POST /api/v1/factories {name, displayName?, files: Record<string,string>} → FactorySummary|{errors}
GET  /api/v1/factories/:name → Factory (CR + status)
PUT  /api/v1/factories/:name {files} → Factory
DELETE /api/v1/factories/:name → 204
POST /api/v1/validate {files} → {valid, errors[], graph, components}
GET  /api/v1/factories/:name/graph → {nodes, edges}
GET  /api/v1/factories/:name/yaml → {files}
GET  /api/v1/graph/preview (POST validate) — same as validate graph
```
All under same-origin `/api` via nginx proxy to `api-service:8080`. Frontend uses `fetch` with JSON; no K8s token in browser.

### FR10 — CRD & Operator
- CRD: `factories.factory.openfactory.dev`, `v1alpha1`, Namespaced, `spec` with `displayName?`, `source.inline.files` (map), `factorySpec?` (preserve), `status` with `conditions`, `phase`, `observedGeneration`, `factoryHash`, `components`, `blueprintGraph`, `validationErrors`. See `api/config/crd/bases/factory.yaml`.
- Operator: watches `Factory`, checks `source.inline.files` → parses `factory.yaml` → validates → derives `graph` (nodes from `spec.blueprint.stages`, edges from `to`, gates overlay) → patches status. Handles delete (no finalizer MVP).
- RBAC: ServiceAccounts `software-factory-operator` (CR read/write + ConfigMap read) and `software-factory-api` (Factory CRUD + events).

### FR11 — Deployment
- Images: `quay.io/rcook/software-factory:latest` (UI nginx) + `quay.io/rcook/software-factory-api:latest` + `quay.io/rcook/software-factory-operator:latest`, built via `Containerfile*` from UBI9.
- Kustomize base: `deploy/base/` (namespace, CRD, RBAC, Deployments/Replica 1, Services, NetworkPolicy, ConfigMaps for nginx/api). Overlay `deploy/overlays/<namespace>/` generated by `deploy/deploy.sh <namespace>` (derives Route host from cluster ingress domain if no Route).
- Route: Edge TLS, host `software-factory-<ns>.<ingressDomain>`, to `ui-service:8080`.
- Probes: UI liveness `/`, readiness `/_health` via nginx; API `/api/v1/health`; Operator `/healthz`.
- Resource: UI 100m/128Mi, API 100m/128Mi, Operator 100m/128Mi, PVC not required MVP.

### FR12 — Security & Quality
- Headers: CSP `default-src 'self'`, HSTS, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, `Permissions-Policy` (no camera/mic), CORP/COOP.
- Pods: runAsUser 1001, readOnlyRootFS, allowPrivilegeEscalation false, seccomp RuntimeDefault, drop ALL caps.
- Tests: `npm run lint:check` (oxlint), `npm run build`, `go vet ./...`, `playwright` smoke for list/detail/graph (local kind), no destructive live writes without flag.
- `ocr` gate before commit/push.

## Acceptance Criteria

1. User uploads example `factory.yaml` (from `warp-factory-examples`) → graph renders immediately with >2 stages + 1 gate → save → Factory CR exists (`oc get factory` shows Ready=True) → detail page shows same graph.
2. Invalid `factory.yaml` (missing foreman) shows validation errors both before and after save, with `status.conditions Valid=False` and message pointing to missing worker.
3. Factory list shows counts, filters, pagination; click navigates to detail; delete removes CR.
4. Blueprint DAG shows `when` edge labels on hover and gate diamonds; clicking stage opens drawer with `prompt` + `gates`.
5. YAML tab renders tree with copy/download; edit + save updates CR and re-validates.
6. Frontend deployed to emerg cluster, Route reachable, dark/light toggle persists, headers present, NetworkPolicy enforced.
7. `npm run build` + `go vet` + `oc kustomize build deploy/base | oc apply --dry-run` all green.

## Non-Functional

- Build: `npm ci` deterministic, no audit issues, container built by digest-pinned base (`ubi9/nginx-126@sha256:...`, `ubi9/go-toolset@sha256:...`).
- Perf: List 100 factories < 1s TTFB (mock), graph 50 nodes < 200ms layout.
- A11y: PF components, axe-core no violations on list/detail, keyboard nav for graph + drawer.

## Risks

- CRD size limit — mitigate with ConfigMapRef path for large trees (stub).
- JS YAML parse differences vs Go — canonicalize via shared schemas + server re-check.
- Topology lib bundle size — fallback to custom SVG if @patternfly/react-topology too heavy.

## Appendix — Example Factory (for seeds)

Minimal `factory.yaml` for manual test:

```yaml
schemaVersion: "0.2.0"
name: demo-factory
repositories: [{owner: acme, name: demo}]
workerDefaults: {model: gpt-4o, runner: small}
blueprint:
  worker: foreman
  start: {to: triage}
  stages:
    triage:
      worker: foreman
      prompt: Research scope.
      to: [{stage: implement, when: Ready}, {stage: handoff, when: Question}]
    implement:
      worker: implementer
      prompt: {file: stages/implement.md}
      gates:
        review: {prompt: Approve PR, outputs: "approved or revise"}
      to: handoff
    handoff:
      worker: foreman
      prompt: Respond with PR link.
      to: end
```
