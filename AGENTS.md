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

- Phase 0 scaffolded: brainstorm/spec/plan + frontend shell (Overview/Factories/Import/Detail with Blueprint graph) + CRD + API stub + operator skeleton.
- Next: `npm ci && npm run build` smoke, wire js-yaml + AJV validation, fetch schemas, implement CRUD + graph, then deploy to emerg `software-factory` namespace.

## Reference

- Open Factory Spec v0.2.0: https://github.com/warpdotdev/open-factory-spec
- OpenShift Console Overview screenshot (2026-12-22) + Pipelines visual parity
- enmaas-patternfly: `~/git/enmaas-patternfly` (PF6 + deploy.sh pattern)

## Rules

- ocr gate before every commit/push
- Emerg cluster: new namespace `software-factory` only
- Images: `quay.io/rcook/software-factory*` — pin digests for prod
