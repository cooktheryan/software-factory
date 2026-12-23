# Brainstorm — Software Factory (Open Factory Spec + PatternFly Pipelines UX)

Date: 2026-12-22
Status: Draft (MCP superpowers brainstorm)
Cluster: api.emerg.pcbk.p1.openshiftapps.com:6443 — OCP 4.21.18 ROSA (dark console theme)
Reference UI: OpenShift Console Overview (screenshot 2026-12-22) + OpenShift Pipelines/ Tekton Dashboard

## 1. Problem Framing

### What is a Software Factory?
From `open-factory-spec@v0.2.0` (warpdotdev/open-factory-spec): a declarative, version-controlled system of agents, workflows, triggers, execution environments, governance controls, and evaluation loops. Defined as structured Markdown+YAML:

```
factory.yaml
imports/<alias>.yaml
stages/<name>.md
automations/<name>/automation.md
workers/<foreman>/worker.md (+ skills/)
runners/<name>.yaml
webhooks/<name>.yaml
skills/** (SKILL.md)
scorers/<slug>/scorer.md
benchmarks/<suite>/suite.yaml + tasks/
```

Three pillars: Workers/Runners/Environments → Blueprint workflows (stages/transitions/gates) → Evaluation (scorers/benchmarks).

### Pain to Solve
Teams scattering orchestration logic across prompts/SKILL.md with no visualization, versioning, governance, or measurement. Need Infrastructure-as-Code equivalent for agent systems, with Tekton-like visual confidence.

### Success Criteria (MVP)
- User uploads `factory.yaml` (+ companion files) via ConfigMap or Git URL → immediate visual factory graph (Blueprint DAG) like Pipelines.
- Single Factory CRD persists factory spec + status; Operator validates against JSON Schema + cross-file invariants.
- PatternFly 6 React SPA, OpenShift-native (restricted-v2, non-root 1001, OAuth proxy, Route), mirroring enmaas-patternfly deploy model.
- Pipeline-like views: Factory list → Factory detail (Overview/Blueprint/Workers/Runners/Automations/Webhooks/YAML) → Run history with stage status + gates.
- No custom DB; CRD status + PVC for artifact/logs when needed.

## 2. Decisions (User-Confirmed)

1. **Scope A+B**: Designer (YAML CRUD + visualization + validation) AND runtime foundation (Factory CRD + controller that can dispatch work). Execution does not need full agent harness day-1, but CRD must support it.
2. **Single Factory CRD** for now: `factory.openfactory.dev/v1alpha1, Kind=Factory`. Not per-component CRDs. Holds entire spec tree.
3. **UI like enmaas-patternfly**: Vite 8 + React 19 + TS + PF6 (react-core/table/charts/icons), react-router, same Containerfile/Deploy pattern (UBI nginx, reverse-proxy, CSP headers, NetworkPolicy).
4. **Default MVP plan**: Factory definition + blueprint (stages/transitions/gates) + workers + runners + automations + webhooks. Defer imports/bundles, scorers/benchmarks, shared Warp components to phase 2.
5. **Go operator**: `cmd/operator` with controller-runtime, kubebuilder layout; frontend Go proxy or direct K8s API.
6. **Storage**: CRD `.status` for run/validation state; PVC only for artifacts/logs/benchmark replays.
7. **Ingest**: ConfigMap upload + Git repo URL import + raw YAML paste. Visual graph renders on upload before apply.
8. **OpenShift focused**: ROSA, restricted-v2 SCC, OAuth proxy sidecar option, Kustomize + deploy.sh parameterized on namespace.
9. **Security**: Same as enmaas-patternfly — CSP/HSTS, non-root, readOnlyRootFS, drop ALL, NetworkPolicy.
10. **Full superpowers workflow**: brainstorm → spec → plan → tasks.

## 3. User Experience Flows (Pipelines Parity)

### Design Language
- Dark console theme (OCP Overview cards: Details/Status/Activity/Cluster utilization) — support PF6 dark via `ThemeProvider`.
- Pipelines parity: Left nav like OCP (Core platform → Home/Overview/Projects/Search/Workloads → Factories/Pipeline-like section). Top masthead Red Hat OpenShift Service on AWS style, but product = "Software Factory".
- Cards: Getting started (like screenshot), Details (Factory API address, Factory ID, infra provider, version), Status (conditions: Valid/Ready/Workers/Runners), Activity (recent FactoryRuns).
- DAG visualization: horizontal pipeline (Tekton style) — Start → [stage boxes] → End, with gate diamonds (human approvals) and conditional edge labels ("when: ..."). Uses PF Topology or custom SVG. Click stage → drawer with worker, prompt, inputs/outputs, gates.
- List pages: PF Table with status icons, search/filter, pagination (PF pattern).
- Log view: Tekton TaskRun log streaming — tabbed stage logs, follow, download.

### Core Flows
1. **Create Factory**: "Import Factory" button → modal: [Upload factory.yaml + zip] | [Git URL + path + ref] | [Paste YAML] → client-side AJV validation against `schemas/*.schema.json` → render Blueprint graph preview → "Create" → POST to K8s (Factory CR). Shows validation errors inline (duplicate keys, missing foreman, unreachable stage).
2. **Factory Overview**: Detail page with 4 cards + Blueprint graph + component inventory (N workers, N runners, N automations, N webhooks) → drill to tabs.
3. **Blueprint Tab**: Interactive DAG + YAML source toggle (Monaco editor). Gate approvals inline (if runtime exists).
4. **Workers/Runners/Automations Tabs**: Tables → drawer detail (worker.md frontmatter+body, runner platform/image/shape/setup, automation triggers/filters).
5. **Run History**: FactoryRun list (if B) with status (Succeeded/Failed/Running), duration, triggeredBy. Click → stage timeline (like PipelineRun).
6. **Edit**: YAML editor with live validation + "Save" → patch Factory CR `spec.factoryRef` (optimistic + server re-validate).

### Edge Cases
- Empty factory (no blueprint) → show "static workers" view, no DAG.
- Invalid YAML → status condition `Valid=False` with message list, graph shows error badge.
- Large factory (10+ stages, nested scopes) → DAG auto-layout, minimap, collapse scopes.
- Git import failure → status `Ready=False, reason=SourceUnavailable`.

## 4. Kubernetes-Native Architecture

### CRD: Single Factory
```yaml
apiVersion: apiextensions.k8s.io/v1
kind: CustomResourceDefinition
metadata: { name: factories.factory.openfactory.dev }
spec:
  group: factory.openfactory.dev
  versions:
  - name: v1alpha1
    served: true
    storage: true
    schema:
      openAPIV3Schema:
        properties:
          spec:
            properties:
              displayName: {type: string}
              description: {type: string}
              source: # oneOf
                properties:
                  configMapRef: {name, key, namespace}
                  git: {url, ref, path} # future
                  inline: {factoryYaml: string, files: map<string,string>}
              factorySpec: # openFactorySpec v0.2.0 factory.yaml content as structured object (x-kubernetes-preserve-unknown-fields)
              # OR raw combined tree validated server-side
            required: [factorySpec]
          status:
            properties:
              conditions: [{type, status, reason, message, lastTransitionTime}]
              observedGeneration: integer
              phase: {enum: [Pending, Validating, Ready, Failed]}
              factoryHash: string
              components: {workers: int, runners: int, automations: int, webhooks: int, stages: int}
              blueprintGraph: {nodes: [], edges: []} # derived for UI cache
              validationErrors: [{path, message}]
            ...
  scope: Namespaced
```

Initially `spec.source.inline` for MVP (UI uploads full tree as map); `configMapRef` for GitOps.

### Operator (`cmd/operator`)
- Controller: `FactoryReconciler` — watches Factory CR + owned ConfigMaps.
- Validate: fetch `schemas/` (embedded), run `kube-openapi` + custom invariants (SPEC.md §5: worker containment, blueprint reachability, foreman uniqueness, runner refs).
- Derive `status.blueprintGraph` (DAG nodes/edges) + `status.components` counts.
- Conditions: `Valid` (schema + invariants), `Ready` (Valid + source reachable), `Degraded`.
- Future: spawn Jobs for workers (runner pod with init clone + harness), manage FactoryRuns.

### Backend API (Go `cmd/api`)
- Same binary or separate Deployment? For MVP: simple Go API that proxies K8s API + validates YAML (so frontend can avoid direct RBAC to CRD). Or frontend talks directly via `kube` SA token + RBAC.
- Decision: **API proxy** (like enmaas-patternfly nginx proxy but to K8s API) — keeps frontend same-origin, no CORS, handles validation.
- Endpoints:
  - `POST /api/v1/validate` {files: map} → {valid, errors[], graph}
  - `GET /api/v1/factories`, `POST /api/v1/factories`, `GET /api/v1/factories/:name`, `DELETE`, `PATCH`
  - `GET /api/v1/factories/:name/graph` → derived DAG
  - `GET /api/v1/factories/:name/yaml` → reconstructed tree
  - `GET /api/v1/health`

### Frontend (PF6 SPA)
- Vite proxy in dev → Go API (localhost:8081) → K8s via kubeconfig.
- Prod nginx (UBI) → `/api` → `api-service:8080`.
- Auth: OpenShift OAuth proxy sidecar (port 4180) + `X-Forwarded-User` → like mem0 demo. Or simple ServiceAccount token for now, with RBAC Role for `factories`.

### Storage
- `status` for validation + counts + graph cache.
- PVC (`factory-artifacts`) only when FactoryRuns produce logs/artifacts; not required for MVP viewer.

## 5. Risks & Mitigations

| Risk | Mitigation |
|---|---|
| Factory tree large (MD+YAML) exceeds CRD size (etcd 1MB) | Store inline only for MVP small examples; support ConfigMapRef for large trees; use `spec.source.configMapRef` pattern |
| Client-side validation diverges from server | Share schemas (git submodule or embed) + server authoritative re-validate on reconcile |
| Blueprint DAG complexity (nested scopes, 20+ stages) | Custom layout with dagre, scope collapse, minimap; defer to simple horizontal for MVP (flat stages) |
| Tekton visual fidelity | Use PF Topology + copy OCP Pipelines CSS variables; test against PipelineRun screenshots |
| RBAC for multi-tenant | Namespace-scoped Factory; ClusterRole for read; OAuth proxy injects user; defer per-user isolation |
| UBI image CVEs | Pin digest, Trivy scan in CI, Dependabot |

## 6. Phased Delivery

**Phase 1 — Scaffold (this init)**
- Repo layout, package.json, PF6, AppShell with OCP-like nav, placeholder pages, Containerfile, deploy/Kustomize, CRD YAML.
- Spec + plan docs.

**Phase 2 — Factory Core (MVP)**
- Go API `/validate` using embedded schemas + SPEC §5 invariants; returns graph.
- Frontend: Factory list (mock), Import modal with file upload + Monaco YAML + live validation, Blueprint graph (static), Worker/Runner tables.
- CRD + Operator that validates and fills status; deploy to emerg cluster namespace `software-factory`.

**Phase 3 — GitOps + Live**
- ConfigMapRef source, Git URL importer, ArgoCD sync, status live from cluster.
- OAuth proxy sidecar, RBAC, NetworkPolicy, Route with TLS edge.

**Phase 4 — Runtime (B)**
- FactoryRun CRD, Job runner, stage execution, logs streaming, gate approvals (ManualApprovalGate-like).

**Phase 5 — Evaluation**
- Scorers/benchmarks, import bundles, shared components, comparison view.

## 7. Open Questions for Spec

- Git import: support only public GitHub or also private via Secret ref?
- Factory name vs `factory.yaml` `name` field — which is canonical? Use CR name = factory.yaml name, validate match.
- Monorepo versioning: tag images `quay.io/rcook/software-factory:{ui,api,operator}`?
- Example factories: bundle `warp-factory-examples` subset for demo?

## 8. Visual Spec (from OCP Screenshot)

- Masthead: Red Hat logo + "OpenShift Service on AWS" → replace with Red Hat logo + "Software Factory" ; right utilities (app launcher, bell with badge, help, user menu).
- Left nav dark sidebar, collapsible sections: Core platform (Home/Overview/Projects/Search/API Explorer/Events), Ecosystem (Software Catalog/Installed Operators/Helm), Workloads (Factories, FactoryRuns, Runners, etc), GitOps, etc.
- Content: Overview header with star, tabs (Cluster/Factory), Getting started card (3 columns), Details/Status/Activity cards (white on dark), utilization charts.
- Factory page should reuse this card grammar for factory detail.
