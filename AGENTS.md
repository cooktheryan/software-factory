# Project context — software-factory

## Active feature

Spec: `specs/001-factory-mvp/spec.md`
Plan: `specs/001-factory-mvp/plan.md`
Brainstorm: `specs/001-factory-mvp/brainstorm.md`

## Stack

- Vite 8 + React 19 + TypeScript
- PatternFly 6 (`@patternfly/react-core@6.7`, `react-table`, `react-topology`, `react-icons`) — dark/light toggle, OpenShift console parity
- Go 1.23 API (`cmd/api`) + Operator (`cmd/operator`) — single Factory CRD `factory.openfactory.dev/v1alpha1`
- Deploy: UBI9 nginx (SPA + /api proxy), Go micro images, Kustomize, Route Edge TLS, NetworkPolicy, restricted-v2 (1001)

## Status

- Phase 0 scaffolded: brainstorm/spec/plan + `specs/001-factory-mvp/tasks.md` (fullsend gold tasks 1–3) + frontend shell + CRD + API/operator skeleton.
- Phase 1 tasks 1–3 done (2026-12-23): `Makefile:fetch-schemas` + `src/lib/factory/{validate,invariants,graph}.ts` (SPEC §5 + 6-dim review) + `internal/{validation,graph}/` (Go embed + cycle/reachability + foreman uniqueness) + `examples/triage-prioritize/` (fullsend triage/prioritize RICE foreman). `go vet`/`npm build` parity via `Makefile:lint/vet/test/cover/check-patch-coverage`.
- Next: `make test && make check-patch-coverage` (80% target/75% floor per `fullsend/skills/check-patch-coverage`), wire AJV `schemas/*.schema.json` live in `src/lib/factory/validate.ts`, implement K8s CRUD in `cmd/api`/`cmd/operator`, then `deploy/deploy.sh software-factory` to emerg.

## Reference

- Open Factory Spec v0.2.0: https://github.com/warpdotdev/open-factory-spec
- OpenShift Console Overview screenshot (2026-12-22) + Pipelines visual parity
- enmaas-patternfly: `~/git/enmaas-patternfly` (PF6 + deploy.sh pattern)

## Rules

- ocr gate before every commit/push
- Emerg cluster: new namespace `software-factory` only
- Images: `quay.io/rcook/software-factory*` — pin digests for prod
