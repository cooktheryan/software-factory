package validation

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func validFactoryTree() map[string]string {
	return map[string]string{
		"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
repositories:
  - owner: acme
    name: demo
workerDefaults:
  runner: small
  model: gpt-4o
blueprint:
  worker: foreman
  start:
    to: triage
  stages:
    triage:
      worker: foreman
      prompt: triage it
      to: implement
    implement:
      worker: implementer
      prompt: do it
      to: end
`,
		"workers/foreman/worker.md":     "---\nworkerRole: foreman\n---\nforeman prompt\n",
		"workers/implementer/worker.md": "---\nworkerRole: custom\n---\nimpl\n",
		"runners/small.yaml":            "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\ninstanceShape:\n  vcpus: 2\n  memoryGb: 4\n",
	}
}

func TestValidateTree_Valid(t *testing.T) {
	res := ValidateTree(validFactoryTree())
	if !res.Valid {
		t.Fatalf("expected valid, got errors: %+v", res.Errors)
	}
	if res.Components.Workers != 2 || res.Components.Runners != 1 || res.Components.Stages != 2 {
		t.Fatalf("components mismatch %+v", res.Components)
	}
	if res.Hash == "" {
		t.Fatal("hash empty")
	}
}

func TestValidateTree_MissingFactoryYaml(t *testing.T) {
	res := ValidateTree(map[string]string{})
	if res.Valid {
		t.Fatal("expected invalid for missing factory.yaml")
	}
}

func TestValidateTree_YAMLParseError(t *testing.T) {
	res := ValidateTree(map[string]string{"factory.yaml": "{{{{"})
	if res.Valid {
		t.Fatal("expected invalid YAML")
	}
}

func TestValidateTree_SchemaVersion(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = strings.ReplaceAll(f["factory.yaml"], `"0.2.0"`, `"0.1.0"`)
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected invalid schemaVersion")
	}
}

func TestValidateTree_MutualExclusion(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = strings.ReplaceAll(f["factory.yaml"], "workerDefaults:", "workerDefaults:\n  runner: small\nagentDefaults:")
	res := ValidateTree(f)
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "mutually exclusive") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected mutual exclusion error, got %+v", res.Errors)
	}
}

func TestValidateTree_MissingName(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = strings.ReplaceAll(f["factory.yaml"], "name: demo", "name: \"\"")
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected invalid name")
	}
}

func TestValidateTree_ForemanUniqueness_None(t *testing.T) {
	f := validFactoryTree()
	f["workers/foreman/worker.md"] = "---\nworkerRole: custom\n---\nhi\n"
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected invalid foreman missing")
	}
}

func TestValidateTree_ForemanUniqueness_Duplicate(t *testing.T) {
	f := validFactoryTree()
	f["workers/other/worker.md"] = "---\nworkerRole: foreman\n---\nsecond\n"
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected duplicate foreman invalid")
	}
}

func TestValidateTree_RunnerRefMissing(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = strings.ReplaceAll(f["factory.yaml"], "runner: small", "runner: nonexistent")
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected runner ref invalid")
	}
}

func TestValidateTree_StageReservedName(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = strings.ReplaceAll(f["factory.yaml"], "triage:", "start:")
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected reserved name invalid")
	}
}

func TestValidateTree_StageDNS1123(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = strings.ReplaceAll(f["factory.yaml"], "triage:", "TriAge:")
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected DNS1123 invalid")
	}
}

func TestValidateTree_BlueprintWorkerNotForeman(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = strings.ReplaceAll(f["factory.yaml"], "worker: foreman", "worker: implementer")
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected blueprint.worker foreman check")
	}
}

func TestValidateTree_YmlOnlyFactoryAccepted(t *testing.T) {
	f := validFactoryTree()
	f["factory.yml"] = f["factory.yaml"]
	delete(f, "factory.yaml")
	res := ValidateTree(f)
	if !res.Valid {
		t.Fatalf("factory.yml-only tree must be valid, got %+v", res.Errors)
	}
	// Error paths must point at the manifest that exists, not a
	// hard-coded factory.yaml.
	f["factory.yml"] = "schemaVersion: \"0.2.0\"\nname: demo\n" // missing repositories/blueprint
	res = ValidateTree(f)
	paths := ""
	for _, e := range res.Errors {
		paths += e.Path + " "
		if strings.Contains(e.Path, "factory.yaml") {
			t.Errorf("error path %q references factory.yaml in a yml-only tree", e.Path)
		}
	}
	if !strings.Contains(paths, "factory.yml") {
		t.Errorf("expected factory.yml paths, got %+v", res.Errors)
	}
}

func TestValidateTree_PathTraversalRejected(t *testing.T) {
	f := validFactoryTree()
	f["workers/../evil.md"] = "# escape\n"
	res := ValidateTree(f)
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, `must not contain "." or ".." segments`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected path-traversal rejection, got %+v", res.Errors)
	}
}

func TestValidateTree_EdgeToMalformedStageNotValidTarget(t *testing.T) {
	// A stage whose value is not a mapping gets a shape error, and edges to
	// it must not count as valid transitions (no fake reachability).
	f := validFactoryTree()
	f["factory.yaml"] = `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: good}
  stages:
    good: {worker: foreman, prompt: hi, to: bad}
    bad: "not-a-mapping"
`
	res := ValidateTree(f)
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, `"bad" not found`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected edge-to-malformed-stage rejection, got %+v", res.Errors)
	}
}

func TestValidateTree_DuplicateFactoryManifest(t *testing.T) {
	f := validFactoryTree()
	f["factory.yml"] = "schemaVersion: \"0.2.0\"\nname: dupe\n"
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected duplicate factory.yaml + factory.yml to be invalid")
	}
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "exactly one factory manifest") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected duplicate-manifest error, got %+v", res.Errors)
	}
}

func TestValidateTree_NestedScopeValid(t *testing.T) {
	// Nested scopes (stage.start + stage.stages) recurse through the same
	// graph checks as the top level — a valid nested blueprint is accepted.
	f := validFactoryTree()
	f["factory.yaml"] = `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: outer}
  stages:
    outer:
      worker: foreman
      to: end
      start: {to: inner}
      stages:
        inner: {worker: foreman, prompt: hi, to: end}
`
	res := ValidateTree(f)
	if !res.Valid {
		t.Fatalf("expected valid nested scope, got %+v", res.Errors)
	}
}

func TestValidateTree_NestedScopeCycleRejected(t *testing.T) {
	// Cycles inside a nested scope must be detected there too.
	f := validFactoryTree()
	f["factory.yaml"] = `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: outer}
  stages:
    outer:
      worker: foreman
      to: end
      start: {to: loop}
      stages:
        loop: {worker: foreman, prompt: hi, to: loop}
`
	res := ValidateTree(f)
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "cycle detected") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected nested-scope cycle detection, got %+v", res.Errors)
	}
}

func TestValidateTree_StartConditionalToEndRejected(t *testing.T) {
	// start.to: [{stage: end, ...}] must be rejected the same way as the
	// direct string form — a start→end edge makes the blueprint a no-op.
	f := validFactoryTree()
	f["factory.yaml"] = `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start:
    to:
      - stage: end
        when: skip everything
  stages:
    only:
      worker: foreman
      prompt: hi
      to: end
`
	f["runners/small.yaml"] = "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\n"
	res := ValidateTree(f)
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, `must not be "end" directly`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected start.to conditional end rejection, got %+v", res.Errors)
	}
}

func TestValidateTree_StartToEndDirect(t *testing.T) {
	f := validFactoryTree()
	// minimal factory with start->end directly
	f["factory.yaml"] = `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint: {worker: foreman, start: {to: end}, stages: {only: {worker: foreman, prompt: hi, to: end}}}
`
	f["runners/small.yaml"] = "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\n"
	res := ValidateTree(f)
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "must not be \"end\" directly") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected start.to end direct error, got %+v", res.Errors)
	}
}

func TestValidateTree_CycleDetection(t *testing.T) {
	f := validFactoryTree()
	// create cycle triage->implement->triage
	f["factory.yaml"] = `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: triage}
  stages:
    triage: {worker: foreman, prompt: hi, to: implement}
    implement: {worker: implementer, prompt: hi, to: triage}
`
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected cycle error")
	}
	hasCycle := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "cycle detected") {
			hasCycle = true
		}
	}
	if !hasCycle {
		t.Fatalf("expected cycle message, got %+v", res.Errors)
	}
}

func TestValidateTree_UnreachableStage(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: triage}
  stages:
    triage: {worker: foreman, prompt: hi, to: end}
    orphan: {worker: foreman, prompt: hi, to: end}
`
	res := ValidateTree(f)
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "not reachable from start") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected unreachable error, got %+v", res.Errors)
	}
}

func TestValidateTree_NoTermination(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: triage}
  stages:
    triage: {worker: foreman, prompt: hi, to: implement}
    implement: {worker: foreman, prompt: hi, to: implement}
`
	res := ValidateTree(f)
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "must terminate") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected termination error, got %+v", res.Errors)
	}
}

func TestValidateTree_GateMissing(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: triage}
  stages:
    triage:
      worker: foreman
      prompt: hi
      gates:
        review:
          when: always
          prompt: ""
          outputs: ""
      to: end
`
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected gate validation")
	}
}

func TestValidateTree_WorkerNotFound(t *testing.T) {
	f := validFactoryTree()
	f["factory.yaml"] = strings.ReplaceAll(f["factory.yaml"], "worker: implementer", "worker: ghost")
	res := ValidateTree(f)
	if res.Valid {
		t.Fatal("expected worker not found")
	}
}

func TestValidateTree_ComponentsCount(t *testing.T) {
	f := validFactoryTree()
	f["automations/nightly/automation.md"] = "---\ntrigger: cron\n---\nbody\n"
	f["webhooks/github.yaml"] = "authMode: token\n"
	res := ValidateTree(f)
	if res.Components.Automations != 1 || res.Components.Webhooks != 1 {
		t.Fatalf("components count wrong %+v", res.Components)
	}
}

func TestValidateTree_ConditionalEdge(t *testing.T) {
	files := map[string]string{
		"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: triage}
  stages:
    triage:
      worker: foreman
      prompt: hi
      to:
        - stage: implement
          when: ready
        - stage: end
          when: done
    implement:
      worker: implementer
      prompt: hi
      to: end
`,
		"workers/foreman/worker.md":     "---\nworkerRole: foreman\n---\n",
		"workers/implementer/worker.md": "---\nworkerRole: custom\n---\n",
		"runners/small.yaml":            "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\n",
	}
	res := ValidateTree(files)
	if !res.Valid {
		t.Fatalf("expected valid conditional edges, got %+v", res.Errors)
	}
}

func TestValidateTree_ExampleTriagePrioritize(t *testing.T) {
	// The gold-standard example must stay valid (guards schema/example drift).
	files := map[string]string{}
	root := "../../examples/triage-prioritize"
	err := filepath.Walk(root, func(p string, fi os.FileInfo, err error) error {
		if err != nil || p == root || fi.IsDir() {
			return nil
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		files[strings.TrimPrefix(p, root+"/")] = string(b)
		return nil
	})
	if err != nil {
		t.Fatalf("walk example: %v", err)
	}
	res := ValidateTree(files)
	if !res.Valid {
		t.Fatalf("examples/triage-prioritize must validate, got %+v", res.Errors)
	}
}

func TestValidateTree_BlueprintExtendsInvalidRefFallsBack(t *testing.T) {
	// "not-a-reference" doesn't match sharedBlueprintRef (no <alias>/<name>,
	// no warp/ prefix), so inline checks must still apply and demand worker.
	files := map[string]string{
		"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  extends: not-a-reference
`,
		"workers/foreman/worker.md": "---\nworkerRole: foreman\n---\n",
		"runners/small.yaml":        "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\n",
	}
	res := ValidateTree(files)
	found := false
	for _, e := range res.Errors {
		if strings.HasPrefix(e.Path, "factory.yaml#blueprint.worker") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected inline blueprint.worker error for invalid extends, got %+v", res.Errors)
	}
}

func TestValidateTree_BlueprintExtendsSkipsInline(t *testing.T) {
	// Import case: blueprint.extends references a shared blueprint; the upstream
	// schema then forbids inline worker/start/stages, so inline-graph invariants
	// (blueprint.worker, stages, reachability) must not fire.
	files := map[string]string{
		"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  extends: warp/shared@v1
`,
		"workers/foreman/worker.md": "---\nworkerRole: foreman\n---\n",
		"runners/small.yaml":        "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\n",
	}
	res := ValidateTree(files)
	for _, e := range res.Errors {
		if strings.HasPrefix(e.Path, "factory.yaml#blueprint.worker") ||
			strings.HasPrefix(e.Path, "factory.yaml#blueprint.start") ||
			strings.HasPrefix(e.Path, "factory.yaml#blueprint.stages") {
			t.Errorf("inline blueprint invariant fired for extends-only blueprint: %+v", e)
		}
	}
}

func TestValidateTree_XPhaseAllowed(t *testing.T) {
	// Phase grouping uses the spec-compliant x-phase extension field (^x- patternProperties),
	// not name prefixes — upstream factory.schema.json forbids "/" in stage names.
	files := map[string]string{
		"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: start-work}
  stages:
    start-work:
      worker: foreman
      prompt: hi
      x-phase: construction
      to: end
`,
		"workers/foreman/worker.md": "---\nworkerRole: foreman\n---\n",
		"runners/small.yaml":        "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\n",
	}
	res := ValidateTree(files)
	if !res.Valid {
		t.Fatalf("expected x-phase stage to be valid, got %+v", res.Errors)
	}
}

func TestValidateTree_XPhaseEmptyRejected(t *testing.T) {
	files := map[string]string{
		"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: start-work}
  stages:
    start-work:
      worker: foreman
      prompt: hi
      x-phase: ""
      to: end
`,
		"workers/foreman/worker.md": "---\nworkerRole: foreman\n---\n",
		"runners/small.yaml":        "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\n",
	}
	res := ValidateTree(files)
	if res.Valid {
		t.Fatal("expected empty x-phase to be invalid")
	}
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, "x-phase must be a non-empty string") {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected x-phase error, got %+v", res.Errors)
	}
}

func TestValidateTree_StageNameSlashRejected(t *testing.T) {
	// Parity with upstream factory.schema.json: "/" in stage names is forbidden.
	files := map[string]string{
		"factory.yaml": `
schemaVersion: "0.2.0"
name: demo
repositories: [{owner: acme, name: demo}]
workerDefaults: {runner: small}
blueprint:
  worker: foreman
  start: {to: "construction/start"}
  stages:
    "construction/start": {worker: foreman, prompt: hi, to: end}
`,
		"workers/foreman/worker.md": "---\nworkerRole: foreman\n---\n",
		"runners/small.yaml":        "platform:\n  os: linux\n  linux:\n    dockerImage: quay.io/example/sandbox:latest\n",
	}
	res := ValidateTree(files)
	if res.Valid {
		t.Fatal("expected slash in stage name to be invalid")
	}
	found := false
	for _, e := range res.Errors {
		if strings.Contains(e.Message, `must not contain "/"`) {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected slash rejection error, got %+v", res.Errors)
	}
}
