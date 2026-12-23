# Tasks 001 — Factory MVP (with fullsend gold standard)

Date: 2026-12-23
Branch: 001-mem0-agent-demo → 001-factory-mvp (active: software-factory repo)

This tasks file extends `plan.md` with actionable, reviewable tasks that adopt
`fullsend-ai/fullsend` + `fullsend-ai/agents` as the gold standard. Reference:
`specs/001-factory-mvp/brainstorm.md`, `spec.md`, `plan.md`, and codebase
`README.md` + `AGENTS.md`.

## Fullsend practices adopted

- **Agent design**: 7 agents (`triage`, `code`, `review`, `fix`, `prioritize`, `retro`, `scribe`) with harness `agent` + `pre_script` + `post_script` + `policy` + `providers` + `validation_loop` (JSON Schema) — see `agents/harness/*.yaml`.
- **Skills**: `code-review` (6 dimensions: correctness/security/intent-coherence/style/docs/cross-repo/UX/risk), `code-implementation`, `pr-review` orchestrator, `check-patch-coverage` (80% target/75% floor), `finding-ids`, `merge-queue`, `adr-corner`, `cutting-releases`.
- **Pipeline**: Execution stack 5 layers (dispatch → infra → sandbox → harness → runtime) + `policies/base.yaml` filesystem/landlock/process isolation, no network except providers.
- **Ops**: `CODEOWNERS`, `COMMITS.md` conventional, `LADDER.md`, `CONTRIBUTING.md`, `ARCHITECTURE.md` + ADRs as living docs.
- **Quality gates**: `pre-commit` (gitleaks, semgrep, pinact, prettier), `skillsaw` lint, `go vet`, `codecov patch` gate, E2E/behaviour suites.

We adopt these for the factory: thorough invariant validation, patch-coverage gating,
foreman-as-triage + prioritize-as-RICE, and sandbox-aware worker definitions.

## Task breakdown (in dependency order)

### Phase 1 — Frontend scaffold smoke (Task 1)
**Status**: DONE (scaffold exists).
- [x] `Makefile:fetch-schemas` pulls `schemas/*.schema.json` from `warpdotdev/open-factory-spec@main`.
- [x] `vite.config.ts` proxies `/api` → Go API, PF6 dark parity via `lib/theme.tsx`.
- [x] Shell routes: `/`, `/factories`, `/factories/import`, `/factories/:name`, `/factories/:name/:tab`.
- [x] Verify: `npm ci`, `npm run build` green, `go vet ./...` green, `oc kustomize build deploy/base | oc apply --dry-run=client` green.
- [x] Images pinned digest (ubi9), non-root 1001, NetworkPolicy, Route Edge.

### Phase 1 — Factory list/detail shell with mock (Task 2)
**Status**: IN PROGRESS — enhance to fullsend UX parity (see fullsend `docs/` guides).
- [ ] `src/pages/FactoriesPage.tsx`: PF `Table` + `Toolbar` filters (search/phase) + pagination (5/10/20) + empty state Import CTA, mock → live fallback (`listFactories()` with PF `Label` phase).
- [ ] `src/pages/FactoryDetailPage.tsx`: Overview cards (Details/Status/Components/Activity per spec FR4) + Blueprint mini-graph + validation `AlertGroup`.
- [ ] `src/components/AppShell.tsx`: sidebar `NavGroup` core/workloads/ecosystem, masthead Red Hat logo + theme toggle, PF `Page` managed sidebar.
- [ ] `src/pages/ImportPage.tsx`: Upload/Paste/Git tabs, `js-yaml` file map, `FileUpload` + `jszip` handling, live error list.
- [ ] `src/pages/OverviewPage.tsx`: Getting started 3-col card (mirrors OCP Overview screenshot) + recent factories.
- Completion: `npm run build` + axe-core no violations on list/detail, keyboard nav for graph/drawer.

### Phase 1 — AJV validation + graph derivation (Task 3)
**Status**: NEXT — this file's 1–3 focus, fullsend-grade validation.
- [ ] Task 3a — Validation thoroughness (code-review 6 dims):
  - `src/lib/factory/validate.ts` + `src/lib/factory/invariants.ts`: expand from current ~30 lines to full SPEC §5: foreman uniqueness (exactly one `workerRole: foreman` via `workers/*/worker.md` frontmatter), `workerDefaults` vs `agentDefaults` mutual exclusion, runner refs existence (`runners/*.yaml` basename set), blueprint worker is foreman, stages unique + reserved names, `start.to` + `stage.to` reachability + acyclic (DAG cycle detection), `spawnableBy` no `blueprint`, gate fields (`when`/`prompt`/`outputs`) required, repository `owner/name` DNS-1123, extended `params`/`staffing` shape.
  - `internal/validation/validate.go`: embed `schemas/` (`go:embed schemas/*.schema.json`) and port same invariants Go-side (`ValidateTree(files)` returns `{valid, errors[], components, hash, graph}`), returning `ValidationError{path,message,schemaRef}` with JSON-pointer style paths mirroring AJV (`factory.yaml#blueprint.stages.<name>`). Ensure server is authoritative re-validator (client preview + operator patch `status.validationErrors`).
- [ ] Task 3b — Graph derivation/layout:
  - `src/lib/factory/graph.ts` + `internal/graph/graph.go`: Derive `FactoryGraph {nodes: [start, ...stages, end], edges}` from `blueprint.stages` + `start.to`/`stage.to` (string or `{stage, when}[]`); gate diamond overlay per stage; layout via cycle-bounded layers (already iteration-bound `maxIter=100`) + handle unreachable nodes; frontend uses dagre fallback sized to 50 nodes <200ms; backend emits `x,y,width,height` for status cache.
- [ ] Task 3c — Coverage & security parity:
  - `Makefile`: add `check-patch-coverage` (80% target, 75% floor) per `fullsend/skills/check-patch-coverage/SKILL.md` (git diff `main` → `PKGS` → `go test -coverprofile` → `go tool cover -func | grep changed` → fail if any fn <80%), plus `lint`, `fmt`, `vet` that mirror fullsend's `make lint` (`skillsaw`, `gitleaks`, `semgrep`, `pinact`). Add Go `_test.go` for `internal/validation` + `internal/graph` (table-driven, ≥80% patch coverage).
  - Workers/foreman gold example: `examples/triage-prioritize/` factory tree that models `fullsend-ai/agents/agents/triage.md` (issue sufficiency + duplicate search + control labels) and `prioritize.md` (RICE). Blueprint: `triage → prioritize → implement → review → handoff` with `foreman` worker owning triage/prioritize/spec and `implementer` owning code.

## Acceptance (for Tasks 1–3)

1. `make fetch-schemas && npm run build && go vet ./... && go test ./... -cover && make check-patch-coverage` all green on `main`.
2. Invalid `factory.yaml` (missing foreman / dangling runner / cyclic `to`) shows same errors client (AJV + invariants `AlertGroup`) and server (`status.conditions Valid=False` with `factory.yaml#...` path) — no divergence.
3. `factory.yaml` example from `spec.md` Appendix preview renders Blueprint graph immediately (4 stages + 1 gate) → create → CR `Ready=True` → detail graph matches preview.
4. Example foreman worker `workers/foreman/worker.md` documents triage steps and RICE, is accepted by validator, and appears in Factory Detail Workers table with Markdown body.
5. Deployed to emerg `software-factory` namespace via `deploy/deploy.sh software-factory`, Route reachable with CSP/HSTS headers, NetworkPolicy enforced.

## Out of scope for 1–3 (Phase 2/3)

- `imports/<alias>.yaml` + `warp/` shared resolution, `scorers/`/`benchmarks/` deep UI, Git URL importer (stub), `FactoryRun` Jobs/logs streaming + gate approvals, multi-ns/ArgoCD, OIDC per-user isolation.

## Phase 1.5 — Aidlc/Karkhana-Aware Extensions (Lifts 1–4)

Adopt `awslabs/aidlc-workflows` v2.12 (MIT-0) harness-neutral core as complementary to `open-factory-spec` + `fullsend` sandbox + `karkhana` deterministic gates. Reference: `aidlc-workflows/docs/guide/04-phases-and-stages.md`, `harness-engineering/00-overview.md`, `core/aidlc-common/conductor.md`, `AGENTS.md` four tenets.

- [ ] **Lift 1 — Engine/conductor split (determinism-first)**
  - Keep `internal/validation/validate.go` + `internal/graph/graph.go:86` as engine (deterministic routing); wire `go:embed schemas/*.schema.json` already → `status.phase: Verifying|Planning|Building|Gating` only via operator, never prompt. Conductor remains agent in `runners/small.yaml`.
  - Add `FactoryStatus.phase` enum extension: `Pending, Validating, Planned, Building, Gating, Ready, Failed` + `VerificationGate` conditions `Gate1/2/3` (orphaned artifacts, missing links).
  - Acceptance: `make vet && go test ./...` green; engine owns `next`/`report` not stage prompt.

- [ ] **Lift 2 — 5-phase superset (33 stages)**
  - Expand `FactorySpec.blueprint` examples to allow `initialization/ideation/inception/construction/operation` leaf stages before legacy `triage` flow; PF `FactoryGraph.tsx` colors by phase (Init purple/Idea green/Inception blue/Construction orange/Operation pink) matching `docs/guide/04-phases-and-stages.md`.
  - Add `allowPhasePrefix` flag in `src/lib/factory/invariants.ts:4` + `internal/validation/validate.go` (stage names may contain `/` prefix for phase grouping, still DNS-1123 suffix).
  - Acceptance: example `factory.yaml` with 5-phase prefix renders DAG with phase bands.

- [ ] **Lift 3 — Spaces/intents + audit (workspace)**
  - Add `spec.space?: string` (default `default`) + `spec.intent?: string` + `status.intent: {uuid, dirName, scope, repos}` to `api/v1alpha1/factory_types.go:29` + `api/config/crd/bases/factory.yaml:35`. Add printer column `Space`.
  - Introduce `FactoryRun` placeholder CRD `factoryruns.factory.openfactory.dev` (mirrors aidlc `aidlc/spaces/<space>/intents/<YYMMDD>-<label>/{aidlc-state.md,audit/}`) with `spec.factoryRef`, `status.auditRef` → PVC `factory-audit` (ReadWriteOnce, 1Gi) when `status.auditRef` present.
  - Acceptance: `oc get factory -A` filters by space; `FactoryRun` creates audit PVC mount in operator.

- [ ] **Lift 4 — Rules/sensors/Guard Policy (data not code)**
  - Add `spec.guardPolicy: strict|relaxed|off` + `spec.rules: string[]` + `spec.sensors: {stage, sensor, blocking: bool}` to CRD/types; operator enforces: `strict` reopens `Plan Approval` on edits, `relaxed` continues with warning condition.
  - Wire `sensors/` ConfigMap (e.g. `sensor-lint`) as advisory/blocking check mirroring `aidlc-workflows/core/sensors/` + `karkhana/bench` — surface as `status.conditions: SensorCheck` and PF Alert in ImportPage.
  - Add `memory/org.md|team.md|project.md` mount via `spec.knowledgeConfigMapRef` (optional) to `runners/small.yaml` env.
  - Acceptance: editing `spec.rules` under `strict` flips `Ready→Gating`; blocking sensor failure sets `Failed` with `reason: SensorBlocked`.

## Next action

Implement Lifts 1–4 sequentially in this branch, running `ocr` gate before every `git commit`/`git push`. Update `specs/001-factory-mvp/spec.md` FR10/FR11 + `plan.md` Architecture to reflect new CRD fields before coding each lift.
