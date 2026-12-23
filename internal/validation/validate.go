package validation

import (
	"crypto/sha256"
	"fmt"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

type Result struct {
	Valid      bool              `json:"valid"`
	Errors     []ValidationError `json:"errors"`
	Components Components        `json:"components"`
	Hash       string            `json:"hash"`
}

type ValidationError struct {
	Path      string `json:"path"`
	Message   string `json:"message"`
	SchemaRef string `json:"schemaRef,omitempty"`
}

type Components struct {
	Workers     int `json:"workers"`
	Runners     int `json:"runners"`
	Automations int `json:"automations"`
	Webhooks    int `json:"webhooks"`
	Stages      int `json:"stages"`
}

var dns1123Re = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?$`)
var repoRe = regexp.MustCompile(`^[a-zA-Z0-9_./\-]+$`)

// edge is a directed blueprint transition used by reachability and cycle checks.
type edge struct{ from, to string }

// validBlueprintRef reports whether blueprint.extends holds a usable
// shared-blueprint reference per common.schema.json#/$defs/sharedBlueprintRef:
// warp/<name>@<selector>, <alias>/<name> (sharedImportRef), or a mapping with
// source + name (sharedSourceRef). Anything else is not a valid import, so
// inline-graph invariants must still apply.
var warpRefRe = regexp.MustCompile(`^warp/[a-z0-9][a-z0-9_-]*@[^@\s][^@\r\n]*$`)

// sharedImportRef mirrors common.schema.json's pattern exactly:
// <alias>/<name> where neither part contains / \ : * ? [ ] whitespace or @,
// and (via the `not` pattern) never starts with warp/ or team/ and has no
// "." or ".." path segments.
var sharedImportRefRe = regexp.MustCompile(`^[^/\\:*?\[\]\s@]+/[^/\\:*?\[\]\x00-\x1f\x7f-\x9f@\s](?:[^/\\:*?\[\]\x00-\x1f\x7f-\x9f@]*[^/\\:*?\[\]\x00-\x1f\x7f-\x9f@\s])?$`)
var importPathEscapeRe = regexp.MustCompile(`(^|/)\.\.?(/|$)`)

// isSharedRef reports whether a runner/worker reference is a shared
// (<alias>/<name>, warp/<name>@<sel>) rather than local reference. Shared
// references resolve server-side; the schema owns their exact shapes.
func isSharedRef(s string) bool {
	return strings.Contains(s, "/")
}

func validBlueprintRef(v interface{}) bool {
	switch t := v.(type) {
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return false
		}
		if warpRefRe.MatchString(s) {
			return true
		}
		if !sharedImportRefRe.MatchString(s) {
			return false
		}
		if strings.HasPrefix(s, "warp/") || strings.HasPrefix(s, "team/") {
			return false
		}
		return !importPathEscapeRe.MatchString(s)
	case map[string]interface{}:
		// sharedSourceRef: {source, path?, name} — source/name must be
		// non-empty and free of path-escape segments (defense-in-depth; the
		// schema owns the exact import.schema.json shapes).
		src, hasSrc := t["source"].(string)
		name, hasName := t["name"].(string)
		if !hasSrc || !hasName {
			return false
		}
		src, name = strings.TrimSpace(src), strings.TrimSpace(name)
		return src != "" && name != "" &&
			!strings.Contains(src, "..") && !strings.Contains(name, "..") &&
			!strings.HasPrefix(src, "/") && !strings.HasPrefix(name, "/")
	}
	return false
}

// ValidateTree validates an Open Factory Spec tree represented as path→content.
// Mirrors TS src/lib/factory/invariants.ts (SPEC §5 + fullsend 6-dim review).
func ValidateTree(files map[string]string) Result {
	var errs []ValidationError
	// File paths must stay inside the factory tree — reject absolute paths
	// and traversal segments up front (paths come from user-supplied inline
	// specs). Segment-based: "foo..bar" is a legal name, ".." is not.
	for p := range files {
		bad := strings.HasPrefix(p, "/")
		for _, seg := range strings.Split(p, "/") {
			if seg == "." || seg == ".." {
				bad = true
				break
			}
		}
		if bad {
			errs = append(errs, ValidationError{Path: p, Message: "file path must be relative and must not contain \".\" or \"..\" segments"})
		}
	}
	_, hasYaml := files["factory.yaml"]
	_, hasYml := files["factory.yml"]
	if hasYaml && hasYml {
		return Result{Valid: false, Errors: []ValidationError{{Path: "factory.yaml", Message: "both factory.yaml and factory.yml present — exactly one factory manifest allowed"}}}
	}
	manifest := "factory.yaml"
	if !hasYaml {
		manifest = "factory.yml"
	}
	var raw string
	if hasYaml {
		raw = files["factory.yaml"]
	} else if hasYml {
		raw = files["factory.yml"]
	} else {
		return Result{Valid: false, Errors: []ValidationError{{Path: "factory.yaml", Message: "missing factory.yaml (required at factory root)"}}}
	}
	var spec map[string]interface{}
	// Surface any embedded-schema compile problems so schema validation can
	// never be silently unavailable.
	for _, p := range schemaCompileProblems {
		errs = append(errs, ValidationError{Path: "schemas", Message: fmt.Sprintf("embedded %s — schema validation unavailable", p)})
	}
	var specRaw interface{}
	if err := yaml.Unmarshal([]byte(raw), &specRaw); err != nil {
		return Result{Valid: false, Errors: append(errs, ValidationError{Path: manifest, Message: fmt.Sprintf("YAML parse: %v", err)})}
	}
	spec, isMap := specRaw.(map[string]interface{})
	if !isMap || spec == nil {
		return Result{Valid: false, Errors: append(errs, ValidationError{Path: manifest, Message: manifest + " must be a YAML mapping (object) at root"})}
	}
	if sv, _ := spec["schemaVersion"].(string); sv != "0.2.0" {
		errs = append(errs, ValidationError{Path: manifest + "#schemaVersion", Message: `schemaVersion must be "0.2.0"`})
	}
	if n, _ := spec["name"].(string); strings.TrimSpace(n) == "" {
		errs = append(errs, ValidationError{Path: manifest + "#name", Message: "name is required"})
	}

	// repositories thorough
	if repos, ok := spec["repositories"].([]interface{}); !ok || len(repos) == 0 {
		errs = append(errs, ValidationError{Path: manifest + "#repositories", Message: "at least one repository required"})
	} else {
		for i, r := range repos {
			m, _ := r.(map[string]interface{})
			if m == nil {
				errs = append(errs, ValidationError{Path: fmt.Sprintf(manifest+"#repositories[%d]", i), Message: "repository entry must be a mapping with owner + name"})
				continue
			}
			owner, _ := m["owner"].(string)
			name, _ := m["name"].(string)
			if strings.TrimSpace(owner) == "" || !repoRe.MatchString(owner) {
				errs = append(errs, ValidationError{Path: fmt.Sprintf(manifest+"#repositories[%d].owner", i), Message: "repository owner required (alphanum, ., _, -, / for nested namespaces)"})
			}
			if strings.TrimSpace(name) == "" || !repoRe.MatchString(name) {
				errs = append(errs, ValidationError{Path: fmt.Sprintf(manifest+"#repositories[%d].name", i), Message: "repository name required (alphanum, ., _, -)"})
			}
		}
	}

	if _, hasWD := spec["workerDefaults"]; !hasWD {
		if _, hasAD := spec["agentDefaults"]; !hasAD {
			if _, hasExt := spec["extends"]; !hasExt {
				errs = append(errs, ValidationError{Path: manifest, Message: "one of workerDefaults/agentDefaults/extends required"})
			}
		}
	}
	if wd, hasWD := spec["workerDefaults"]; hasWD {
		if ad, hasAD := spec["agentDefaults"]; hasAD && wd != nil && ad != nil {
			errs = append(errs, ValidationError{Path: manifest + "#workerDefaults", Message: "workerDefaults and agentDefaults mutually exclusive"})
		}
	}

	// JSON Schema validation (embedded schemas) — mirrors TS AJV path
	if compiledFactory != nil {
		for _, se := range validateWithSchema(compiledFactory, spec) {
			p := se.Path
			if p == "" {
				p = manifest
			} else {
				p = manifest + "#" + p
			}
			errs = append(errs, ValidationError{Path: p, Message: se.Message, SchemaRef: se.SchemaRef})
		}
	}
	// Companion files: workers/*/worker.md frontmatter and runners/*.yaml
	for p, content := range files {
		if strings.HasPrefix(p, "workers/") && strings.HasSuffix(p, "/worker.md") {
			fm, fmErr := parseFrontmatterStrict(content)
			if fmErr != nil {
				errs = append(errs, ValidationError{Path: p, Message: fmt.Sprintf("worker.md missing or invalid frontmatter: %v", fmErr)})
			} else if compiledWorker != nil {
				for _, se := range validateWithSchema(compiledWorker, fm) {
					pp := p
					if se.Path != "" {
						pp = p + "#" + se.Path
					}
					errs = append(errs, ValidationError{Path: pp, Message: se.Message, SchemaRef: se.SchemaRef})
				}
			}
		} else if strings.HasPrefix(p, "runners/") && (strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")) {
			var rRaw interface{}
			if err := yaml.Unmarshal([]byte(content), &rRaw); err != nil {
				errs = append(errs, ValidationError{Path: p, Message: fmt.Sprintf("runner YAML parse error: %v", err)})
			} else if rRaw == nil {
				errs = append(errs, ValidationError{Path: p, Message: "runner file must contain a mapping document, not empty"})
			} else if _, isMap := rRaw.(map[string]interface{}); !isMap {
				// Explicit root-shape error: scalar/array roots must be
				// reported even when the schema is unavailable.
				errs = append(errs, ValidationError{Path: p, Message: "runner file must contain a mapping document at root"})
			} else if compiledRunner != nil {
				for _, se := range validateWithSchema(compiledRunner, rRaw) {
					pp := p
					if se.Path != "" {
						pp = p + "#" + se.Path
					}
					errs = append(errs, ValidationError{Path: pp, Message: se.Message, SchemaRef: se.SchemaRef})
				}
			}
		} else if strings.HasPrefix(p, "automations/") && strings.HasSuffix(p, "/automation.md") {
			fm, fmErr := parseFrontmatterStrict(content)
			if fmErr != nil {
				errs = append(errs, ValidationError{Path: p, Message: fmt.Sprintf("automation.md missing or invalid frontmatter: %v", fmErr)})
			} else if compiledAutomation != nil {
				for _, se := range validateWithSchema(compiledAutomation, fm) {
					pp := p
					if se.Path != "" {
						pp = p + "#" + se.Path
					}
					errs = append(errs, ValidationError{Path: pp, Message: se.Message, SchemaRef: se.SchemaRef})
				}
			}
		} else if strings.HasPrefix(p, "webhooks/") && (strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")) {
			var wRaw interface{}
			if err := yaml.Unmarshal([]byte(content), &wRaw); err != nil {
				errs = append(errs, ValidationError{Path: p, Message: fmt.Sprintf("webhook YAML parse error: %v", err)})
			} else if wRaw == nil {
				errs = append(errs, ValidationError{Path: p, Message: "webhook file must contain a mapping document, not empty"})
			} else if _, isMap := wRaw.(map[string]interface{}); !isMap {
				// Explicit root-shape error: scalar/array roots must be
				// reported even when the schema is unavailable (parity with
				// runners and TS).
				errs = append(errs, ValidationError{Path: p, Message: "webhook file must contain a mapping document at root"})
			} else if compiledWebhook != nil {
				for _, se := range validateWithSchema(compiledWebhook, wRaw) {
					pp := p
					if se.Path != "" {
						pp = p + "#" + se.Path
					}
					errs = append(errs, ValidationError{Path: pp, Message: se.Message, SchemaRef: se.SchemaRef})
				}
			}
		}
	}

	// Build runner catalogue and worker roles from files
	runnerNames := map[string]bool{}
	for p := range files {
		if strings.HasPrefix(p, "runners/") && (strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")) {
			base := strings.TrimPrefix(p, "runners/")
			base = strings.TrimSuffix(strings.TrimSuffix(base, ".yaml"), ".yml")
			runnerNames[base] = true
		}
	}
	workerPaths := []string{}
	workerRoles := map[string]map[string]interface{}{} // name -> frontmatter
	for p, content := range files {
		if strings.HasPrefix(p, "workers/") && strings.HasSuffix(p, "/worker.md") {
			workerPaths = append(workerPaths, p)
			fm := parseFrontmatter(content)
			name := strings.TrimPrefix(p, "workers/")
			name = strings.TrimSuffix(name, "/worker.md")
			// A worker's identity is its single directory name — reject
			// empty (workers//worker.md) and multi-segment names.
			if name == "" || strings.Contains(name, "/") {
				errs = append(errs, ValidationError{Path: p, Message: "worker directory name must be a single non-empty path segment (workers/<name>/worker.md)"})
				continue
			}
			workerRoles[name] = fm
			if r, ok := fm["runner"].(string); ok && r != "" && !isSharedRef(r) && !runnerNames[r] {
				errs = append(errs, ValidationError{Path: p + "#runner", Message: fmt.Sprintf(`runner "%s" not found in runners/`, r)})
			}
		}
	}

	// workerDefaults.runner check — shared runner references (<alias>/<name>,
	// warp/…) resolve server-side; only local names must exist in runners/.
	if wd, ok := spec["workerDefaults"].(map[string]interface{}); ok {
		if r, _ := wd["runner"].(string); r != "" && !isSharedRef(r) && !runnerNames[r] {
			errs = append(errs, ValidationError{Path: manifest + "#workerDefaults.runner", Message: fmt.Sprintf(`runner "%s" not found in runners/`, r)})
		}
	}
	if ad, ok := spec["agentDefaults"].(map[string]interface{}); ok {
		if r, _ := ad["runner"].(string); r != "" && !isSharedRef(r) && !runnerNames[r] {
			errs = append(errs, ValidationError{Path: manifest + "#agentDefaults.runner", Message: fmt.Sprintf(`runner "%s" not found in runners/`, r)})
		}
	}

	// Foreman uniqueness: exactly one workerRole: foreman
	foremen := []string{}
	for n, fm := range workerRoles {
		if role, _ := fm["workerRole"].(string); role == "foreman" {
			foremen = append(foremen, n)
		}
	}
	if len(workerPaths) > 0 && len(foremen) == 0 {
		errs = append(errs, ValidationError{Path: "workers", Message: "exactly one worker must have workerRole: foreman (none found)"})
	}
	if len(foremen) > 1 {
		errs = append(errs, ValidationError{Path: "workers", Message: fmt.Sprintf("exactly one worker must have workerRole: foreman (found %d: %s)", len(foremen), strings.Join(foremen, ", "))})
	}

	// Blueprint invariants — full
	if bpRaw, ok := spec["blueprint"]; ok {
		if bp, ok := bpRaw.(map[string]interface{}); ok {
			// blueprint.extends holds a valid shared-blueprint reference — inline-graph
			// invariants do not apply. A null/empty extends is not a valid reference,
			// so fall through to inline checks (which then report missing worker/stages).
			if ext, hasExtends := bp["extends"]; hasExtends && validBlueprintRef(ext) {
				// Import blueprint: the schema forbids inline worker/start/stages
				// alongside extends — mirror it so a mixed document is never
				// accepted here, even when schema validation is unavailable.
				for _, k := range []string{"worker", "start", "stages"} {
					if _, has := bp[k]; has {
						errs = append(errs, ValidationError{Path: fmt.Sprintf(manifest+"#blueprint.%s", k), Message: fmt.Sprintf("blueprint.%s must not be set alongside extends (import blueprints define these)", k)})
					}
				}
			} else {
				validateScope(bp, manifest+"#blueprint", workerRoles, foremen, &errs)
			}
		} else {
			// Non-mapping blueprint: report the shape explicitly so it is never
			// silently skipped when schema validation is unavailable.
			errs = append(errs, ValidationError{Path: manifest + "#blueprint", Message: "blueprint must be a mapping (worker, start, stages)"})
		}
	}
	// Count components
	comps := Components{}
	for p := range files {
		switch {
		case strings.HasPrefix(p, "workers/") && strings.HasSuffix(p, "/worker.md"):
			comps.Workers++
		case strings.HasPrefix(p, "runners/") && (strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")):
			comps.Runners++
		case strings.HasPrefix(p, "automations/") && strings.HasSuffix(p, "/automation.md"):
			comps.Automations++
		case strings.HasPrefix(p, "webhooks/") && (strings.HasSuffix(p, ".yaml") || strings.HasSuffix(p, ".yml")):
			comps.Webhooks++
		}
	}
	if bpRaw, ok := spec["blueprint"]; ok {
		if bp, ok := bpRaw.(map[string]interface{}); ok {
			if stages, ok := bp["stages"].(map[string]interface{}); ok {
				comps.Stages = len(stages)
			}
		}
	}
	h := sha256.Sum256([]byte(raw))
	return Result{Valid: len(errs) == 0, Errors: errs, Components: comps, Hash: fmt.Sprintf("%x", h[:6])}
}

func collectStageNames(stages map[string]interface{}) []string {
	out := make([]string, 0, len(stages))
	// Only stages with a mapping value are valid edge targets — a malformed
	// stage value gets its own shape error; edges to it must not make the
	// graph look reachable/terminating. Reserved graph node names are
	// excluded too: a stage literally named start/end gets its own
	// reserved-name error and must not be treated as a graph node.
	for k, v := range stages {
		if k == "start" || k == "end" {
			continue
		}
		if m, ok := v.(map[string]interface{}); ok && m != nil {
			out = append(out, k)
		}
	}
	return out
}

// validateScope validates one blueprint scope (top-level or nested) against
// the graph invariants: worker/foreman, start.to, stage shapes, edges, and
// per-scope reachability/cycle/termination. Nested scopes (stage.start +
// stage.stages) recurse so every scope gets the same guarantees.
func validateScope(bp map[string]interface{}, path string, workerRoles map[string]map[string]interface{}, foremen []string, errs *[]ValidationError) {
	bpWorker, _ := bp["worker"].(string)
	if strings.TrimSpace(bpWorker) == "" {
		*errs = append(*errs, ValidationError{Path: path + ".worker", Message: "blueprint.worker required (must be foreman)"})
	} else if len(foremen) > 0 && bpWorker != "foreman" {
		isForeman := false
		for _, f := range foremen {
			if f == bpWorker {
				isForeman = true
			}
		}
		if !isForeman {
			if _, has := workerRoles[bpWorker]; !has {
				*errs = append(*errs, ValidationError{Path: path + ".worker", Message: fmt.Sprintf(`blueprint.worker "%s" must be the foreman (found foreman: %s)`, bpWorker, strings.Join(foremen, ", "))})
			} else if m, ok := workerRoles[bpWorker]; ok {
				if role, _ := m["workerRole"].(string); role != "foreman" {
					*errs = append(*errs, ValidationError{Path: path + ".worker", Message: fmt.Sprintf(`blueprint.worker "%s" must have workerRole: foreman`, bpWorker)})
				}
			}
		}
	} else if len(foremen) == 0 && bpWorker != "foreman" && !validBlueprintRef(bpWorker) {
		// No local foreman worker: blueprint.worker must be the shared default
		// "foreman" or a shared-worker reference (shape-checked here; the
		// schema owns full validation). Anything else is a dangling reference.
		*errs = append(*errs, ValidationError{Path: path + ".worker", Message: fmt.Sprintf(`blueprint.worker "%s" must be "foreman", a shared worker reference, or a local worker with workerRole: foreman`, bpWorker)})
	}

	stagesRaw, hasStages := bp["stages"]
	stages, _ := stagesRaw.(map[string]interface{})
	if !hasStages || stages == nil {
		*errs = append(*errs, ValidationError{Path: path + ".stages", Message: "stages required"})
		return
	}
	if len(stages) == 0 {
		*errs = append(*errs, ValidationError{Path: path + ".stages", Message: "blueprint.stages must have at least one stage when blueprint present"})
	}
	for name := range stages {
		if name == "start" || name == "end" || name == "foreman" {
			*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s", path, name), Message: fmt.Sprintf(`stage name "%s" reserved`, name)})
		}
		// Upstream factory.schema.json pattern forbids "/" in stage names — mirror for friendly errors.
		if strings.Contains(name, "/") {
			*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s", path, name), Message: `stage name must not contain "/" (use the x-phase extension field for phase grouping)`})
		}
		if !dns1123Re.MatchString(name) {
			*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s", path, name), Message: `stage name must be DNS-1123 (lowercase alphanum + -, start/end alphanum)`})
		}
	}

	// Collect edges for reachability/cycle — scoped to this blueprint scope.
	var edges []edge

	// start.to — track whether the start edge is valid: reachability and
	// termination checks are meaningless (and noisy) without a usable start.
	startEdgeValid := false
	if start, ok := bp["start"].(map[string]interface{}); !ok || start["to"] == nil {
		*errs = append(*errs, ValidationError{Path: path + ".start.to", Message: "start.to required"})
	} else {
		if s, ok := start["to"].(string); ok && s == "end" {
			*errs = append(*errs, ValidationError{Path: path + ".start.to", Message: `start.to must not be "end" directly (use at least one stage)`})
		}
		errsBefore := len(*errs)
		checkEdges(start["to"], collectStageNames(stages), path+".start.to", errs, &edges, "start")
		startEdgeValid = len(*errs) == errsBefore
	}

	for name, v := range stages {
		st, _ := v.(map[string]interface{})
		if st == nil {
			// Don't silently skip malformed stage values — the schema may be
			// unavailable, so report the shape error here too (parity with TS).
			*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s", path, name), Message: "stage must be a mapping (worker, prompt, to, gates)"})
			continue
		}
		if worker, ok := st["worker"].(string); ok && worker != "" {
			if _, exists := workerRoles[worker]; !exists && worker != "foreman" {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s.worker", path, name), Message: fmt.Sprintf(`worker "%s" not found in workers/`, worker)})
			}
		}
		// x-phase extension: optional 5-phase grouping (aidlc init/idea/inception/construction/operation).
		// Allowed by upstream patternProperties ^x-; validate non-empty when present.
		if xp, ok := st["x-phase"].(string); ok && strings.TrimSpace(xp) == "" {
			*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s.x-phase", path, name), Message: `x-phase must be a non-empty string when present (e.g. "construction")`})
		}
		if t, ok := st["to"]; ok {
			allowed := append(collectStageNames(stages), "end")
			checkEdges(t, allowed, fmt.Sprintf("%s.stages.%s.to", path, name), errs, &edges, name)
		} else {
			*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s.to", path, name), Message: "stage.to required"})
		}
		// gates
		if gRaw, ok := st["gates"]; ok {
			if gm, ok := gRaw.(map[string]interface{}); ok {
				for gName, gVal := range gm {
					g, _ := gVal.(map[string]interface{})
					if g == nil {
						// Parity with TS: a null/scalar gate value gets an explicit
						// shape error, never a silent skip.
						*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s.gates.%s", path, name, gName), Message: "gate must be a mapping with prompt + outputs"})
						continue
					}
					if p, _ := g["prompt"].(string); strings.TrimSpace(p) == "" {
						*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s.gates.%s.prompt", path, name, gName), Message: "gate.prompt required"})
					}
					if o, _ := g["outputs"].(string); strings.TrimSpace(o) == "" {
						*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s.gates.%s.outputs", path, name, gName), Message: "gate.outputs required"})
					}
				}
			} else {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s.gates", path, name), Message: "gates must be a mapping of gate name → {prompt, outputs}"})
			}
		}
		// Nested scope: the stage itself carries start + stages — recurse so
		// the nested graph gets the same edge/reachability/cycle checks.
		if nStages, ok := st["stages"].(map[string]interface{}); ok && nStages != nil {
			validateScope(st, fmt.Sprintf("%s.stages.%s", path, name), workerRoles, foremen, errs)
		}
	}

	// Reachability + cycle + termination. Run whenever stages exist —
	// with zero validated edges, report the graph-level condition once
	// instead of per-stage noise (local field errors already fired).
	if len(edges) == 0 && len(stages) > 0 {
		*errs = append(*errs, ValidationError{Path: path, Message: "blueprint has no valid transitions (start.to/stage.to missing or invalid)"})
	}
	if len(edges) > 0 && startEdgeValid {
		stageNames := collectStageNames(stages)
		reachable := bfs(edges, "start")
		for _, s := range stageNames {
			if !reachable[s] {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s.stages.%s", path, s), Message: fmt.Sprintf(`stage "%s" not reachable from start`, s)})
			}
		}
		// BFS reachability already encodes "some reachable stage reaches end":
		// end is reachable from start iff it's in the reachable set.
		if !reachable["end"] {
			*errs = append(*errs, ValidationError{Path: path, Message: `"end" is not reachable from start (blueprint must terminate)`})
		}
		if cyc := findCycle(edges, append(stageNames, "start", "end")); cyc != nil {
			*errs = append(*errs, ValidationError{Path: path, Message: fmt.Sprintf("cycle detected: %s (blueprint must be DAG)", strings.Join(cyc, " → "))})
		}
	}
}

func checkEdges(to interface{}, allowed []string, path string, errs *[]ValidationError, edges *[]edge, from string) {
	allowedSet := map[string]bool{}
	for _, a := range allowed {
		allowedSet[a] = true
	}
	switch v := to.(type) {
	case string:
		if !allowedSet[v] && v != "end" {
			*errs = append(*errs, ValidationError{Path: path, Message: fmt.Sprintf(`Target "%s" not found in allowed stages [%s]`, v, strings.Join(allowed, ", "))})
		} else if from == "start" && v == "end" {
			*errs = append(*errs, ValidationError{Path: path, Message: `start.to must not be "end" directly (use at least one stage)`})
		} else {
			// Only validated edges participate in reachability/cycle/termination checks.
			*edges = append(*edges, edge{from, v})
		}
	case []interface{}:
		if len(v) == 0 {
			*errs = append(*errs, ValidationError{Path: path, Message: `conditional "to" array must have at least one edge with stage + when`})
		}
		for i, e := range v {
			m, _ := e.(map[string]interface{})
			if m == nil {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s[%d]", path, i), Message: "Each conditional edge needs non-empty stage + when"})
				continue
			}
			stage, _ := m["stage"].(string)
			when, _ := m["when"].(string)
			if strings.TrimSpace(stage) == "" || strings.TrimSpace(when) == "" {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s[%d]", path, i), Message: "Each conditional edge needs non-empty stage + when"})
			} else if !allowedSet[stage] && stage != "end" {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s[%d].stage", path, i), Message: fmt.Sprintf(`Edge target "%s" not found in [%s, end]`, stage, strings.Join(allowed, ", "))})
			} else if from == "start" && stage == "end" {
				*errs = append(*errs, ValidationError{Path: fmt.Sprintf("%s[%d].stage", path, i), Message: `start.to must not be "end" directly (use at least one stage)`})
			} else {
				*edges = append(*edges, edge{from, stage})
			}
		}
	default:
		*errs = append(*errs, ValidationError{Path: path, Message: `to must be string or array of {stage, when}`})
	}
}

func bfs(edges []edge, start string) map[string]bool {
	adj := map[string][]string{}
	for _, e := range edges {
		adj[e.from] = append(adj[e.from], e.to)
	}
	seen := map[string]bool{start: true}
	queue := []string{start}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, nb := range adj[cur] {
			if !seen[nb] {
				seen[nb] = true
				queue = append(queue, nb)
			}
		}
	}
	return seen
}

func findCycle(edges []edge, nodes []string) []string {
	adj := map[string][]string{}
	for _, e := range edges {
		adj[e.from] = append(adj[e.from], e.to)
	}
	state := map[string]int{} // 0 unvisited, 1 visiting, 2 done
	var cycle []string
	var dfs func(u string, stack []string) bool
	dfs = func(u string, stack []string) bool {
		state[u] = 1
		stack = append(stack, u)
		for _, v := range adj[u] {
			if state[v] == 1 {
				idx := -1
				for i, s := range stack {
					if s == v {
						idx = i
						break
					}
				}
				if idx >= 0 {
					cycle = append(append([]string{}, stack[idx:]...), v)
				} else {
					cycle = []string{v, u, v}
				}
				return true
			}
			if state[v] == 0 {
				if dfs(v, stack) {
					return true
				}
			}
		}
		state[u] = 2
		return false
	}
	for _, n := range nodes {
		if state[n] == 0 {
			if dfs(n, nil) {
				break
			}
		}
	}
	return cycle
}

func parseFrontmatter(md string) map[string]interface{} {
	fm, _ := parseFrontmatterStrict(md)
	if fm == nil {
		return map[string]interface{}{}
	}
	return fm
}

// parseFrontmatterStrict reports why a worker.md has no usable frontmatter
// instead of silently degrading to an empty map.
func parseFrontmatterStrict(md string) (map[string]interface{}, error) {
	// --- yaml frontmatter --- body
	if !strings.HasPrefix(md, "---") {
		return nil, fmt.Errorf("missing opening '---' fence")
	}
	rest := strings.TrimPrefix(md, "---")
	// find closing ---
	idx := strings.Index(rest, "\n---")
	if idx == -1 {
		return nil, fmt.Errorf("missing closing '---' fence")
	}
	fmRaw := rest[:idx]
	var out map[string]interface{}
	if err := yaml.Unmarshal([]byte(fmRaw), &out); err != nil {
		return nil, fmt.Errorf("frontmatter is not valid YAML: %w", err)
	}
	if out == nil {
		return nil, fmt.Errorf("frontmatter must be a mapping (e.g. workerRole: foreman)")
	}
	return out, nil
}
