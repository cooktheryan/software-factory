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
